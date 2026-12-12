// 进程、端口与 Win32 顶层窗口探测。零第三方依赖，只使用 Node 标准库与系统命令。
//
// 本文件的所有探测都只读；终止进程树只用于结束本工具自己启动的进程，
// 调用方必须传入自己持有的根 PID。
import { spawn, spawnSync } from 'node:child_process'
import net from 'node:net'
import process from 'node:process'

const WINDOWS = process.platform === 'win32'
const POWERSHELL = process.env.EUCLI_CF_POWERSHELL || 'powershell.exe'

/** 把 PowerShell 脚本编码成 -EncodedCommand 需要的 UTF-16LE base64。 */
function encodePowerShell(script) {
  return Buffer.from(script, 'utf16le').toString('base64')
}

/** 同步运行 PowerShell，返回 stdout 文本；失败时抛出带 stderr 的错误。 */
export function runPowerShell(script, { label = 'PowerShell' } = {}) {
  const result = spawnSync(
    POWERSHELL,
    ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-EncodedCommand', encodePowerShell(script)],
    { encoding: 'utf8', windowsHide: true, maxBuffer: 32 * 1024 * 1024 },
  )
  if (result.error) throw new Error(`${label} 无法执行：${result.error.message}`)
  if (result.status !== 0) {
    const stderr = String(result.stderr || '').trim()
    throw new Error(`${label} 退出码 ${result.status}${stderr ? `：${stderr}` : ''}`)
  }
  return String(result.stdout || '')
}

// ---------------------------------------------------------------------------
// 端口
// ---------------------------------------------------------------------------

/** 探测本机回环端口是否可连接。 */
export function isPortOpen(port, { host = '127.0.0.1', timeoutMs = 1000 } = {}) {
  return new Promise(resolve => {
    const socket = net.connect({ host, port })
    let settled = false
    const finish = open => {
      if (settled) return
      settled = true
      socket.destroy()
      resolve(open)
    }
    socket.setTimeout(timeoutMs)
    socket.once('connect', () => finish(true))
    socket.once('timeout', () => finish(false))
    socket.once('error', () => finish(false))
  })
}

/** 等待端口开始接受连接。 */
export async function waitForPortOpen(port, { timeoutMs = 30_000, intervalMs = 200, label = `端口 ${port}` } = {}) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (await isPortOpen(port)) return
    await sleep(intervalMs)
  }
  throw new Error(`${label} 在 ${timeoutMs}ms 内没有开始监听`)
}

/** 等待端口关闭。 */
export async function waitForPortClosed(port, { timeoutMs = 15_000, intervalMs = 100, label = `端口 ${port}` } = {}) {
  const deadline = Date.now() + timeoutMs
  let lastOpen = false
  while (Date.now() < deadline) {
    lastOpen = await isPortOpen(port)
    if (!lastOpen) return
    await sleep(intervalMs)
  }
  throw new Error(`${label} 在 ${timeoutMs}ms 内没有关闭`)
}

export function sleep(ms) {
  return new Promise(resolve => setTimeout(resolve, ms))
}

// ---------------------------------------------------------------------------
// 进程树
// ---------------------------------------------------------------------------

/**
 * 枚举本机全部进程：PID、父 PID 与可执行文件路径。
 * Windows 用 CIM；其他平台退化为 ps 的输出解析。
 */
export function listProcesses() {
  if (WINDOWS) {
    const stdout = runPowerShell(
      [
        'Get-CimInstance Win32_Process |',
        'Select-Object ProcessId,ParentProcessId,ExecutablePath,Name |',
        'ConvertTo-Json -Compress',
      ].join(' '),
      { label: '列出进程' },
    ).trim()
    if (stdout === '') return []
    const parsed = JSON.parse(stdout)
    const rows = Array.isArray(parsed) ? parsed : [parsed]
    return rows.map(row => ({
      pid: Number(row.ProcessId),
      parentPid: Number(row.ParentProcessId),
      path: row.ExecutablePath ? String(row.ExecutablePath) : '',
      name: row.Name ? String(row.Name) : '',
    }))
  }
  const stdout = spawnSync('ps', ['-axo', 'pid=,ppid=,comm='], { encoding: 'utf8' }).stdout || ''
  return stdout
    .split('\n')
    .map(line => line.trim().split(/\s+/))
    .filter(parts => parts.length >= 3)
    .map(([pid, parentPid, ...rest]) => ({
      pid: Number(pid),
      parentPid: Number(parentPid),
      path: rest.join(' '),
      name: '',
    }))
}

/** 返回以 rootPid 为根的整棵进程树（含根）。 */
export function processTree(rootPid, processes = listProcesses()) {
  const byParent = new Map()
  for (const entry of processes) {
    if (!byParent.has(entry.parentPid)) byParent.set(entry.parentPid, [])
    byParent.get(entry.parentPid).push(entry)
  }
  const result = []
  const queue = [Number(rootPid)]
  const seen = new Set()
  while (queue.length > 0) {
    const pid = queue.shift()
    if (seen.has(pid)) continue
    seen.add(pid)
    const self = processes.find(entry => entry.pid === pid)
    if (self) result.push(self)
    for (const child of byParent.get(pid) || []) queue.push(child.pid)
  }
  return result
}

/** 在进程树里按可执行文件名或路径片段找后代进程。 */
export function findInTree(rootPid, predicate) {
  return processTree(rootPid).filter(predicate)
}

/** 判断 PID 是否还活着。 */
export function isProcessAlive(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false
  try {
    process.kill(pid, 0)
    return true
  } catch {
    return false
  }
}

/** 等待一组 PID 全部退出。 */
export async function waitForPidsGone(pids, { timeoutMs = 15_000, intervalMs = 100, label = '进程树' } = {}) {
  const deadline = Date.now() + timeoutMs
  let alive = []
  while (Date.now() < deadline) {
    alive = pids.filter(isProcessAlive)
    if (alive.length === 0) return
    await sleep(intervalMs)
  }
  throw new Error(`${label} 在 ${timeoutMs}ms 内没有退净，仍在运行：${alive.join('、')}`)
}

/**
 * 结束一棵本工具自己启动的进程树。
 * Windows 用 taskkill /T /F 覆盖孙进程；其他平台对根进程发 SIGKILL。
 */
export function terminateProcessTree(rootPid) {
  if (!Number.isInteger(rootPid) || rootPid <= 0) return
  if (WINDOWS) {
    spawnSync('taskkill.exe', ['/PID', String(rootPid), '/T', '/F'], { windowsHide: true, encoding: 'utf8' })
    return
  }
  try {
    process.kill(rootPid, 'SIGKILL')
  } catch {
    /* 已经退出 */
  }
}

// ---------------------------------------------------------------------------
// Win32 顶层可见窗口
// ---------------------------------------------------------------------------

// 运行工具的进程可能位于非交互窗口站：直接 EnumWindows 看不到用户的桌面。
// 因此同时枚举当前桌面与 OpenInputDesktop 拿到的交互桌面，按 hwnd 去重。
const WINDOW_ENUM_SCRIPT = `
$ErrorActionPreference = 'Stop'
Add-Type @"
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
public static class EuWinEnum {
  private delegate bool EnumWindowsProc(IntPtr hWnd, IntPtr lParam);
  [DllImport("user32.dll", EntryPoint = "EnumWindows")] private static extern bool EnumWindowsCurrent(EnumWindowsProc cb, IntPtr extra);
  [DllImport("user32.dll")] private static extern bool EnumDesktopWindows(IntPtr desktop, EnumWindowsProc cb, IntPtr extra);
  [DllImport("user32.dll", SetLastError = true)] private static extern IntPtr OpenInputDesktop(uint flags, bool inherit, uint access);
  [DllImport("user32.dll")] private static extern bool CloseDesktop(IntPtr desktop);
  [DllImport("user32.dll")] private static extern bool IsWindowVisible(IntPtr hWnd);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] private static extern int GetWindowText(IntPtr hWnd, StringBuilder text, int max);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] private static extern int GetClassName(IntPtr hWnd, StringBuilder text, int max);
  [DllImport("user32.dll")] private static extern int GetWindowTextLength(IntPtr hWnd);
  [DllImport("user32.dll")] private static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint pid);
  [DllImport("user32.dll", EntryPoint = "GetWindowLongPtrW")] private static extern IntPtr GetWindowLongPtr(IntPtr hWnd, int index);

  public static List<string> Visible() {
    var items = new List<string>();
    var seen = new HashSet<long>();
    EnumWindowsProc collect = (hWnd, extra) => {
      if (!IsWindowVisible(hWnd)) return true;
      long handle = hWnd.ToInt64();
      if (!seen.Add(handle)) return true;
      int len = GetWindowTextLength(hWnd);
      var sb = new StringBuilder(len + 1);
      GetWindowText(hWnd, sb, sb.Capacity);
      var cls = new StringBuilder(256);
      GetClassName(hWnd, cls, cls.Capacity);
      uint pid;
      GetWindowThreadProcessId(hWnd, out pid);
      long style = GetWindowLongPtr(hWnd, -20).ToInt64();
      string title = sb.ToString().Replace("\\r", " ").Replace("\\n", " ");
      string className = cls.ToString().Replace("\\r", " ").Replace("\\n", " ");
      items.Add(pid.ToString() + "|" + handle.ToString() + "|" + style.ToString() + "|" + className + "|" + title);
      return true;
    };
    if (!EnumWindowsCurrent(collect, IntPtr.Zero)) {
      // 当前桌面枚举失败时继续尝试交互桌面。
    }
    IntPtr desktop = OpenInputDesktop(0, false, 0x0100);
    if (desktop != IntPtr.Zero) {
      EnumDesktopWindows(desktop, collect, IntPtr.Zero);
      CloseDesktop(desktop);
    }
    return items;
  }
}
"@
[EuWinEnum]::Visible() | ForEach-Object { Write-Output $_ }
`

/** 枚举全部顶层可见窗口，返回 {pid, hwnd, exStyle, className, title}。 */
export function listVisibleTopLevelWindows() {
  if (!WINDOWS) return []
  const stdout = runPowerShell(WINDOW_ENUM_SCRIPT, { label: '枚举顶层窗口' })
  return stdout
    .split(/\r?\n/)
    .map(line => line.trim())
    .filter(Boolean)
    .map(line => {
      const parts = []
      let rest = line
      for (let i = 0; i < 4; i += 1) {
        const index = rest.indexOf('|')
        if (index < 0) return null
        parts.push(rest.slice(0, index))
        rest = rest.slice(index + 1)
      }
      parts.push(rest)
      return {
        pid: Number(parts[0]),
        hwnd: parts[1],
        exStyle: Number(parts[2]),
        className: parts[3],
        title: parts[4],
      }
    })
    .filter(Boolean)
}

const WS_EX_TOOLWINDOW = 0x00000080
const WS_EX_NOACTIVATE = 0x08000000

/**
 * 是否是面向用户的顶层窗口。
 * WebView2 的输入法覆盖层与 Tao 的事件目标窗口会带 WS_EX_TOOLWINDOW / WS_EX_NOACTIVATE，
 * 它们不是应用主窗口，也不会出现在任务栏；主窗口被隐藏时不应把它们算作可见窗口。
 */
export function isUserFacingWindow(window) {
  return (Number(window.exStyle || 0) & (WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE)) === 0
}

/** 返回属于给定 PID 集合的顶层可见窗口。 */
export function visibleWindowsForPids(pids) {
  const wanted = new Set([...pids].map(Number))
  return listVisibleTopLevelWindows().filter(window => wanted.has(window.pid))
}
