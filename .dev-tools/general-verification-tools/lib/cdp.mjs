// 原生 Chrome DevTools Protocol 驱动：零第三方依赖，使用 Node 内置 WebSocket 与 fetch。
//
// 覆盖验证原子需要的全部能力：启动无头 Chromium/Edge、读取 DevToolsActivePort、
// 附着页面目标、带 AbortSignal 的 navigate()、控制台与未捕获异常采集，
// 以及等待、点击、取值等 DOM 助手。桌面档则直接附着 WebView2 暴露的 CDP。
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { sleep, terminateProcessTree } from './process-probe.mjs'

const DEFAULT_TIMEOUT_MS = 30_000

/** 常驻 CDP websocket 连接，按 id 对应请求与响应，并按 method 分发事件。 */
export class CdpConnection {
  constructor(wsUrl) {
    this.wsUrl = wsUrl
    this.ws = null
    this.nextId = 0
    this.pending = new Map()
    this.listeners = new Set()
    this.closed = false
  }

  async open() {
    if (this.ws) return
    const ws = new WebSocket(this.wsUrl)
    await new Promise((resolve, reject) => {
      ws.addEventListener('open', resolve, { once: true })
      ws.addEventListener('error', () => reject(new Error(`无法连接 CDP：${this.wsUrl}`)), { once: true })
    })
    this.ws = ws
    ws.addEventListener('message', event => this.handleMessage(event))
    ws.addEventListener('close', () => this.handleClose())
    ws.addEventListener('error', () => this.handleClose())
  }

  send(method, params = {}, { timeoutMs = DEFAULT_TIMEOUT_MS } = {}) {
    if (!this.ws || this.closed) return Promise.reject(new Error(`CDP 连接已关闭，无法发送 ${method}`))
    const id = ++this.nextId
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id)
        reject(new Error(`CDP ${method} 超时（${timeoutMs}ms）`))
      }, timeoutMs)
      this.pending.set(id, { resolve, reject, timer })
      try {
        this.ws.send(JSON.stringify({ id, method, params }))
      } catch (error) {
        clearTimeout(timer)
        this.pending.delete(id)
        reject(new Error(`CDP ${method} 发送失败：${error.message}`))
      }
    })
  }

  onEvent(listener) {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  close() {
    if (this.closed) return
    this.closed = true
    for (const entry of this.pending.values()) {
      clearTimeout(entry.timer)
      entry.reject(new Error('CDP 连接已关闭'))
    }
    this.pending.clear()
    if (this.ws && this.ws.readyState !== WebSocket.CLOSED) this.ws.close()
    this.ws = null
  }

  handleMessage(event) {
    let frame
    try {
      frame = JSON.parse(String(event.data))
    } catch {
      return
    }
    if (frame.id !== undefined && this.pending.has(frame.id)) {
      const entry = this.pending.get(frame.id)
      this.pending.delete(frame.id)
      clearTimeout(entry.timer)
      if (frame.error) entry.reject(new Error(`CDP 错误（${frame.error.code}）：${frame.error.message}`))
      else entry.resolve(frame.result)
      return
    }
    if (typeof frame.method === 'string') {
      for (const listener of this.listeners) listener(frame)
    }
  }

  handleClose() {
    if (this.closed) return
    this.closed = true
    for (const entry of this.pending.values()) {
      clearTimeout(entry.timer)
      entry.reject(new Error('CDP 连接已断开'))
    }
    this.pending.clear()
  }
}

/** 把一个页面的控制台错误、未捕获异常与 error 级日志收集起来。 */
function createDiagnostics() {
  const consoleErrors = []
  const pageErrors = []
  const logErrors = []
  return {
    consoleErrors,
    pageErrors,
    logErrors,
    get total() {
      return consoleErrors.length + pageErrors.length + logErrors.length
    },
    summary() {
      return {
        consoleErrors: [...consoleErrors],
        pageErrors: [...pageErrors],
        logErrors: [...logErrors],
      }
    },
  }
}

function renderConsoleArgs(args) {
  return (args || [])
    .map(arg => {
      if (arg.type === 'string') return arg.value
      if (arg.value !== undefined) return String(arg.value)
      if (arg.unserializableValue !== undefined) return String(arg.unserializableValue)
      return String(arg.description || arg.type || '')
    })
    .join(' ')
}

/** 一个已附着的页面目标。 */
export class CdpPage {
  constructor(connection, target) {
    this.connection = connection
    this.target = target
    this.diagnostics = createDiagnostics()
    this.detach = connection.onEvent(frame => this.handleEvent(frame))
  }

  handleEvent(frame) {
    if (frame.method === 'Runtime.consoleAPICalled') {
      const type = String(frame.params?.type || '')
      if (type === 'error' || type === 'assert') {
        this.diagnostics.consoleErrors.push({
          type,
          text: renderConsoleArgs(frame.params?.args),
          at: Date.now(),
        })
      }
      return
    }
    if (frame.method === 'Runtime.exceptionThrown') {
      const details = frame.params?.exceptionDetails || {}
      this.diagnostics.pageErrors.push({
        text: String(details.exception?.description || details.text || '未捕获异常'),
        url: details.url || this.target.url,
        line: details.lineNumber,
        column: details.columnNumber,
        at: Date.now(),
      })
      return
    }
    if (frame.method === 'Log.entryAdded') {
      const entry = frame.params?.entry || {}
      if (entry.level === 'error') {
        this.diagnostics.logErrors.push({
          source: entry.source || '',
          text: String(entry.text || ''),
          url: entry.url || '',
          at: Date.now(),
        })
      }
    }
  }

  async enableDiagnostics() {
    await this.connection.send('Page.enable')
    await this.connection.send('Runtime.enable')
    await this.connection.send('Log.enable')
  }

  /** 导航并等待 load 事件；AbortSignal 取消时主动 stopLoading 收口。 */
  async navigate(url, { timeoutMs = DEFAULT_TIMEOUT_MS, signal } = {}) {
    if (signal?.aborted) throw abortError()
    const loaded = this.waitForEvent('Page.loadEventFired', { timeoutMs, signal })
    const result = await this.connection.send('Page.navigate', { url }, { timeoutMs })
    if (result?.errorText) {
      await loaded.catch(() => {})
      throw new Error(`导航到 ${url} 失败：${result.errorText}`)
    }
    try {
      await loaded
    } catch (error) {
      if (error?.name === 'AbortError') {
        await this.connection.send('Page.stopLoading', {}, { timeoutMs: 3000 }).catch(() => {})
      }
      throw error
    }
  }

  waitForEvent(method, { timeoutMs = DEFAULT_TIMEOUT_MS, signal } = {}) {
    return new Promise((resolve, reject) => {
      let done = false
      const finish = (error, value) => {
        if (done) return
        done = true
        clearTimeout(timer)
        unsubscribe()
        signal?.removeEventListener('abort', onAbort)
        if (error) reject(error)
        else resolve(value)
      }
      const unsubscribe = this.connection.onEvent(frame => {
        if (frame.method === method) finish(null, frame.params)
      })
      const timer = setTimeout(() => finish(new Error(`等待 CDP 事件 ${method} 超时`)), timeoutMs)
      const onAbort = () => finish(abortError())
      signal?.addEventListener('abort', onAbort, { once: true })
    })
  }

  async evaluate(expression, { timeoutMs = DEFAULT_TIMEOUT_MS, awaitPromise = false } = {}) {
    const result = await this.connection.send(
      'Runtime.evaluate',
      { expression, returnByValue: true, awaitPromise },
      { timeoutMs },
    )
    if (result?.exceptionDetails) {
      const details = result.exceptionDetails
      throw new Error(`页面表达式失败：${details.exception?.description || details.text || expression}`)
    }
    return result?.result?.value
  }

  /** 轮询一个返回真值的表达式，直到成立或超时。 */
  async waitForFunction(expression, { timeoutMs = 15_000, intervalMs = 120, signal, label = expression } = {}) {
    const deadline = Date.now() + timeoutMs
    let lastError = null
    while (Date.now() < deadline) {
      if (signal?.aborted) throw abortError()
      try {
        const value = await this.evaluate(expression, { timeoutMs: Math.min(5000, timeoutMs) })
        if (value) return value
        lastError = null
      } catch (error) {
        lastError = error
      }
      await sleep(intervalMs)
    }
    const suffix = lastError ? `；最后一次错误：${lastError.message}` : ''
    throw new Error(`等待页面条件超时（${timeoutMs}ms）：${label}${suffix}`)
  }

  async textContent(selector) {
    return this.evaluate(`document.querySelector(${JSON.stringify(selector)})?.textContent ?? null`)
  }

  async bodyText() {
    return this.evaluate('document.body?.innerText ?? ""')
  }

  async clickByText(selector, text, { timeoutMs = 15_000 } = {}) {
    const expression = `(() => {
      const nodes = Array.from(document.querySelectorAll(${JSON.stringify(selector)}));
      const target = nodes.find(node => (node.textContent || '').includes(${JSON.stringify(text)}));
      if (!target) return false;
      target.click();
      return true;
    })()`
    await this.waitForFunction(expression, { timeoutMs, label: `点击包含「${text}」的 ${selector}` })
  }

  async clickSelector(selector, { timeoutMs = 15_000 } = {}) {
    const expression = `(() => {
      const target = document.querySelector(${JSON.stringify(selector)});
      if (!target) return false;
      target.click();
      return true;
    })()`
    await this.waitForFunction(expression, { timeoutMs, label: `点击 ${selector}` })
  }

  /** 用真实 CDP 鼠标指针事件将源元素拖拽到目标元素中心（驱动 @dnd-kit PointerSensor）。 */
  async dragBetween(fromSelector, toSelector, { steps = 16, stepDelayMs = 20, timeoutMs = 15_000 } = {}) {
    const coords = await this.waitForFunction(
      `(() => {
        const from = document.querySelector(${JSON.stringify(fromSelector)});
        const to = document.querySelector(${JSON.stringify(toSelector)});
        if (!from || !to) return null;
        const a = from.getBoundingClientRect();
        const b = to.getBoundingClientRect();
        if (a.width <= 0 || a.height <= 0 || b.width <= 0 || b.height <= 0) return null;
        return {
          x1: Math.round(a.left + a.width / 2),
          y1: Math.round(a.top + a.height / 2),
          x2: Math.round(b.left + b.width / 2),
          y2: Math.round(b.top + b.height / 2),
        };
      })()`,
      { timeoutMs, label: `定位拖拽元素 ${fromSelector} -> ${toSelector}` },
    )
    await this.connection.send('Input.dispatchMouseEvent', {
      type: 'mouseMoved',
      x: coords.x1,
      y: coords.y1,
      buttons: 0,
    })
    await this.connection.send('Input.dispatchMouseEvent', {
      type: 'mousePressed',
      x: coords.x1,
      y: coords.y1,
      button: 'left',
      buttons: 1,
      clickCount: 1,
    })
    for (let i = 1; i <= steps; i += 1) {
      const ratio = i / steps
      const x = Math.round(coords.x1 + (coords.x2 - coords.x1) * ratio)
      const y = Math.round(coords.y1 + (coords.y2 - coords.y1) * ratio)
      await this.connection.send('Input.dispatchMouseEvent', {
        type: 'mouseMoved',
        x,
        y,
        button: 'left',
        buttons: 1,
      })
      await sleep(stepDelayMs)
    }
    await this.connection.send('Input.dispatchMouseEvent', {
      type: 'mouseReleased',
      x: coords.x2,
      y: coords.y2,
      button: 'left',
      buttons: 0,
      clickCount: 1,
    })
  }

  /** 设置 <select> 的值并派发 change，兼容 React 受控组件。 */
  async setSelectValue(selector, value, { timeoutMs = 15_000 } = {}) {
    const expression = `(() => {
      const target = document.querySelector(${JSON.stringify(selector)});
      if (!target) return false;
      const setter = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set;
      setter.call(target, ${JSON.stringify(value)});
      target.dispatchEvent(new Event('change', { bubbles: true }));
      return true;
    })()`
    await this.waitForFunction(expression, { timeoutMs, label: `设置 ${selector} = ${value}` })
  }

  /** 打开自绘 Select 下拉框并点击目标选项（验证真实浮层交互路径）。 */
  async chooseSelectOption(triggerSelector, value, { timeoutMs = 15_000 } = {}) {
    await this.waitForFunction(`Boolean(document.querySelector(${JSON.stringify(triggerSelector)}))`, {
      timeoutMs,
      label: `等待下拉触发器 ${triggerSelector}`,
    })
    const alreadyOpen = await this.evaluate(
      `document.querySelector(${JSON.stringify(triggerSelector)})?.getAttribute('aria-expanded') === 'true'`,
    )
    if (!alreadyOpen) {
      await this.clickSelector(triggerSelector, { timeoutMs })
    }
    await this.waitForFunction(
      `(() => {
        const list = document.querySelector('.cc-select__popover[role="listbox"]');
        if (!list) return false;
        return [...list.querySelectorAll('[role="option"]')].some(n => n.getAttribute('data-value') === ${JSON.stringify(value)});
      })()`,
      { timeoutMs, label: `等待下拉选项 ${value}` },
    )
    const clicked = await this.evaluate(`(() => {
      const list = document.querySelector('.cc-select__popover[role="listbox"]');
      if (!list) return false;
      const opt = [...list.querySelectorAll('[role="option"]')].find(n => n.getAttribute('data-value') === ${JSON.stringify(value)});
      if (!opt) return false;
      opt.click();
      return true;
    })()`)
    if (!clicked) throw new Error(`未能点击下拉选项 ${value}`)
    await this.waitForFunction(
      `!document.querySelector('.cc-select__popover[role="listbox"]') && document.querySelector(${JSON.stringify(triggerSelector)})?.getAttribute('data-select-value') === ${JSON.stringify(value)}`,
      { timeoutMs, label: `确认下拉选中 ${value}` },
    )
  }

  /** 打开自绘 Select 浮层读取全部选项、分组与浮层样式后收起，用于断言渲染完整性。 */
  async inspectSelectPopover(triggerSelector, { timeoutMs = 15_000 } = {}) {
    await this.clickSelector(triggerSelector, { timeoutMs })
    await this.waitForFunction('Boolean(document.querySelector(".cc-select__popover[role=\\"listbox\\"]"))', {
      timeoutMs,
      label: `等待下拉浮层展开 ${triggerSelector}`,
    })
    const info = await this.evaluate(`(() => {
      const list = document.querySelector('.cc-select__popover[role="listbox"]');
      if (!list) return null;
      const style = getComputedStyle(list);
      const rect = list.getBoundingClientRect();
      return {
        values: [...list.querySelectorAll('[role="option"]')].map(n => n.getAttribute('data-value') || ''),
        labels: [...list.querySelectorAll('[role="option"] .cc-select__option-label')].map(n => (n.textContent || '').trim()),
        groupLabels: [...list.querySelectorAll('.cc-select__group-label')].map(n => (n.textContent || '').trim()),
        boxShadow: style.boxShadow,
        width: rect.width,
        height: rect.height,
      };
    })()`)
    await this.evaluate(`(() => { document.querySelector('.cc-select__backdrop')?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true })); return true; })()`)
    await this.waitForFunction('!document.querySelector(".cc-select__popover[role=\\"listbox\\"]")', {
      timeoutMs,
      label: `等待下拉浮层关闭 ${triggerSelector}`,
    })
    return info
  }

  /** 设置 <textarea> 的值并派发 input，兼容 React 受控组件。 */
  async setTextareaValue(selector, value, { timeoutMs = 15_000 } = {}) {
    const expression = `(() => {
      const target = document.querySelector(${JSON.stringify(selector)});
      if (!target) return false;
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set;
      setter.call(target, ${JSON.stringify(value)});
      target.dispatchEvent(new Event('input', { bubbles: true }));
      return true;
    })()`
    await this.waitForFunction(expression, { timeoutMs, label: `输入文本域 ${selector}` })
  }

  close() {
    this.detach()
    this.connection.close()
  }
}

function abortError() {
  const error = new Error('操作已取消')
  error.name = 'AbortError'
  return error
}

// ---------------------------------------------------------------------------
// 浏览器启动与目标附着
// ---------------------------------------------------------------------------

/** 找到可用的 Chromium/Edge；可用 EUCLI_RD_BROWSER 覆盖。 */
export function findBrowserExecutable() {
  if (process.env.EUCLI_RD_BROWSER) {
    if (!fs.existsSync(process.env.EUCLI_RD_BROWSER)) {
      throw new Error(`EUCLI_RD_BROWSER 指向的文件不存在：${process.env.EUCLI_RD_BROWSER}`)
    }
    return process.env.EUCLI_RD_BROWSER
  }
  if (process.platform !== 'win32') {
    for (const candidate of ['/usr/bin/google-chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser']) {
      if (fs.existsSync(candidate)) return candidate
    }
    throw new Error('找不到 Chromium/Chrome；可用 EUCLI_RD_BROWSER 指定路径')
  }
  const candidates = [
    path.join(process.env['ProgramFiles(x86)'] || 'C:\\Program Files (x86)', 'Microsoft', 'Edge', 'Application', 'msedge.exe'),
    path.join(process.env.ProgramFiles || 'C:\\Program Files', 'Microsoft', 'Edge', 'Application', 'msedge.exe'),
    path.join(process.env.ProgramFiles || 'C:\\Program Files', 'Google', 'Chrome', 'Application', 'chrome.exe'),
    path.join(process.env['ProgramFiles(x86)'] || 'C:\\Program Files (x86)', 'Google', 'Chrome', 'Application', 'chrome.exe'),
  ]
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) return candidate
  }
  throw new Error('找不到 Edge/Chrome；可用 EUCLI_RD_BROWSER 指定浏览器路径')
}

/** 等待 DevToolsActivePort 出现并解析端口。 */
export async function waitForDevToolsActivePort(userDataDir, { timeoutMs = 20_000 } = {}) {
  const file = path.join(userDataDir, 'DevToolsActivePort')
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const text = fs.readFileSync(file, 'utf8').trim()
      const [portLine, browserPath] = text.split(/\r?\n/)
      const port = Number(portLine)
      if (Number.isInteger(port) && port > 0) return { port, browserPath: browserPath || '' }
    } catch {
      /* 还没写出来 */
    }
    await sleep(100)
  }
  throw new Error(`Chromium 在 ${timeoutMs}ms 内没有写出 DevToolsActivePort：${file}`)
}

/** 启动无头 Chromium/Edge，返回进程与 CDP 端口。 */
export async function launchHeadlessBrowser({
  exePath = findBrowserExecutable(),
  userDataDir,
  logPath,
  extraArgs = [],
  startupUrl = 'about:blank',
} = {}) {
  if (!userDataDir) throw new Error('launchHeadlessBrowser 缺少 userDataDir')
  fs.mkdirSync(userDataDir, { recursive: true })
  const args = [
    '--headless=new',
    '--remote-debugging-port=0',
    `--user-data-dir=${userDataDir}`,
    '--no-proxy-server',
    '--no-first-run',
    '--no-default-browser-check',
    '--disable-extensions',
    '--disable-sync',
    '--disable-background-networking',
    '--disable-component-update',
    '--disable-default-apps',
    '--disable-features=Translate,MediaRouter',
    '--mute-audio',
    '--hide-scrollbars',
    '--force-device-scale-factor=1',
    '--window-size=1440,1000',
    ...extraArgs,
    startupUrl,
  ]
  const out = logPath ? fs.openSync(logPath, 'a') : 'ignore'
  const child = spawn(exePath, args, {
    windowsHide: true,
    stdio: ['ignore', out, out],
  })
  if (logPath) fs.closeSync(out)
  const exited = new Promise(resolve => child.once('exit', (code, signal) => resolve({ code, signal })))
  const { port } = await waitForDevToolsActivePort(userDataDir)
  await waitForJson(`http://127.0.0.1:${port}/json/version`, { timeoutMs: 15_000 })
  return {
    child,
    pid: child.pid,
    port,
    async close() {
      terminateProcessTree(child.pid)
      await Promise.race([exited, sleep(8000)])
    },
  }
}

const DEFAULT_JSON_PROBE_TIMEOUT_MS = 2000

/** 轮询一个返回 JSON 的 URL。 */
export async function waitForJson(
  url,
  { timeoutMs = 15_000, intervalMs = 150, probeTimeoutMs = DEFAULT_JSON_PROBE_TIMEOUT_MS } = {},
) {
  const deadline = Date.now() + timeoutMs
  let lastError = null
  while (Date.now() < deadline) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(probeTimeoutMs) })
      if (response.ok) return await response.json()
      lastError = new Error(`HTTP ${response.status}`)
    } catch (error) {
      lastError = error
    }
    await sleep(intervalMs)
  }
  throw new Error(`等待 ${url} 超时${lastError ? `：${lastError.message}` : ''}`)
}

/**
 * 附着到 CDP 页面目标。
 * predicate 用于在多个目标中挑出应用页面；缺省时取第一个 page。
 */
export async function attachPageTarget({
  port,
  predicate = target => target.type === 'page',
  timeoutMs = 30_000,
} = {}) {
  const deadline = Date.now() + timeoutMs
  let last = ''
  while (Date.now() < deadline) {
    try {
      const targets = await waitForJson(`http://127.0.0.1:${port}/json/list`, { timeoutMs: 2000 })
      const target = targets.find(predicate)
      if (target?.webSocketDebuggerUrl) {
        const connection = new CdpConnection(target.webSocketDebuggerUrl)
        await connection.open()
        const page = new CdpPage(connection, target)
        await page.enableDiagnostics()
        return page
      }
      last = JSON.stringify(targets.map(item => item.type + ':' + item.url))
    } catch (error) {
      last = error.message
    }
    await sleep(200)
  }
  throw new Error(`在 ${timeoutMs}ms 内没有附着到 CDP 页面目标（最后状态：${last}）`)
}
