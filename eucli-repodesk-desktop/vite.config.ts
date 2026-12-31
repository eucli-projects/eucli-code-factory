import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import type { Plugin } from 'vite'
import react from '@vitejs/plugin-react'
import { devServerPort } from './scripts/lib/launch-config.mjs'

const appDir = path.dirname(fileURLToPath(import.meta.url))
const require = createRequire(import.meta.url)
const browserDirect = process.env.EUCLI_REPODESK_BROWSER_DIRECT === '1'
const DEV_ENDPOINT_PATH = '/__eucli_repodesk_dev_endpoint'
const MATERIAL_ICONS_VIRTUAL_ID = 'virtual:material-icon-svgs'
const MATERIAL_ICONS_RESOLVED_ID = `\0${MATERIAL_ICONS_VIRTUAL_ID}`

/**
 * 离线打包官方 material-icon-theme 的全部 SVG 图标为单一虚拟模块：
 * 零外部 CDN 依赖、零 1200+ 零散静态文件膨胀，dev 与正式 build 行为完全一致。
 */
function materialIconSvgBundle(): Plugin {
  return {
    name: 'eucli-repodesk-material-icon-svgs',
    resolveId(id) {
      if (id === MATERIAL_ICONS_VIRTUAL_ID) return MATERIAL_ICONS_RESOLVED_ID
      return undefined
    },
    load(id) {
      if (id !== MATERIAL_ICONS_RESOLVED_ID) return undefined
      const pkgDir = path.dirname(require.resolve('material-icon-theme/package.json'))
      const iconsDir = path.join(pkgDir, 'icons')
      const entries: Record<string, string> = {}
      for (const fileName of fs.readdirSync(iconsDir)) {
        if (!fileName.endsWith('.svg')) continue
        const stem = fileName.slice(0, -4)
        const raw = fs.readFileSync(path.join(iconsDir, fileName), 'utf8').trim()
        entries[stem] = raw
      }
      return `export default ${JSON.stringify(entries)}\n`
    },
  }
}

/**
 * 浏览器直连适配层：仅用于隔离验证的 serve 模式。
 * 正常 Tauri 开发与正式构建不设置 EUCLI_REPODESK_BROWSER_DIRECT，完全不加载。
 */
function browserDirectAliases(): Record<string, string> {
  const adapter = path.join(appDir, 'src', 'shell', 'browserDirect')
  return {
    '@tauri-apps/api/core': path.join(adapter, 'core.ts'),
    '@tauri-apps/api/event': path.join(adapter, 'event.ts'),
    '@tauri-apps/api/window': path.join(adapter, 'window.ts'),
  }
}

type DevEndpoint = { url: string; token: string; dataDir: string }

function parseDevEndpoint(value: unknown): DevEndpoint {
  if (!value || typeof value !== 'object') throw new Error('开发端点内容不是对象')
  const record = value as Record<string, unknown>
  const url = String(record.url ?? '').trim()
  const token = String(record.token ?? '').trim()
  if (!url.startsWith('ws://127.0.0.1:')) throw new Error(`开发端点地址不是本机 websocket：${url || '<空>'}`)
  if (!token) throw new Error('开发端点缺少会话令牌')
  return { url, token, dataDir: String(record.dataDir ?? '') }
}

/** 读取托管脚本注入的端点：优先文件（可在 Vite 启动后写入），其次环境变量。 */
function readDevEndpoint(): DevEndpoint {
  const file = process.env.EUCLI_REPODESK_DEV_ENDPOINT_FILE
  if (file) return parseDevEndpoint(JSON.parse(fs.readFileSync(file, 'utf8')))
  const url = process.env.EUCLI_REPODESK_DEV_ENDPOINT_URL || ''
  const token = process.env.EUCLI_REPODESK_DEV_ENDPOINT_TOKEN || ''
  if (!url || !token) {
    throw new Error('缺少 EUCLI_REPODESK_DEV_ENDPOINT_FILE 或 URL/TOKEN，托管脚本尚未注入后台端点')
  }
  return parseDevEndpoint({ url, token, dataDir: process.env.EUCLI_REPODESK_DEV_ENDPOINT_DATA_DIR || '' })
}

/** 只读开发端点插件：apply 固定为 serve，未开启浏览器直连时根本不注册。 */
function browserDirectDevEndpoint(): Plugin {
  return {
    name: 'eucli-repodesk-browser-direct-dev-endpoint',
    apply: 'serve',
    configureServer(server) {
      server.middlewares.use(DEV_ENDPOINT_PATH, (request, response) => {
        if (request.method !== 'GET' && request.method !== 'HEAD') {
          response.statusCode = 405
          response.setHeader('Allow', 'GET, HEAD')
          response.end('method not allowed')
          return
        }
        try {
          const endpoint = readDevEndpoint()
          response.statusCode = 200
          response.setHeader('Content-Type', 'application/json; charset=utf-8')
          response.setHeader('Cache-Control', 'no-store')
          response.end(JSON.stringify(endpoint))
        } catch (error) {
          response.statusCode = 503
          response.setHeader('Content-Type', 'text/plain; charset=utf-8')
          response.end(String((error as Error)?.message || error))
        }
      })
    },
  }
}

export default defineConfig(({ command }) => {
  const directServe = command === 'serve' && browserDirect
  if (directServe && !process.env.EUCLI_REPODESK_VITE_CACHE_DIR) {
    throw new Error('浏览器直连模式必须由托管脚本设置 EUCLI_REPODESK_VITE_CACHE_DIR（租约临时目录）')
  }
  return {
    clearScreen: false,
    ...(directServe ? { cacheDir: path.resolve(process.env.EUCLI_REPODESK_VITE_CACHE_DIR as string) } : {}),
    plugins: [react(), materialIconSvgBundle(), ...(directServe ? [browserDirectDevEndpoint()] : [])],
    ...(directServe ? { resolve: { alias: browserDirectAliases() } } : {}),
    server: {
      host: '127.0.0.1',
      // 端口取自启动配置（launch/launch.local.json 的 devServerPort），缺省 1443。
      // 多分支各开一个控制台时，由 eucli-rdd 按分支渲染不同的值；
      // 隔离验证由 Vite 的 --port 覆盖到租约分配的端口。
      port: devServerPort(),
      strictPort: true,
      // 不监听 src-tauri：里面是 Rust 编译产物，Tauri 编译时会锁住文件，
      // vite 的监听碰到被锁的 exe 会以 EBUSY 崩溃，把开发服务器一起带走。
      watch: {
        ignored: ['**/src-tauri/**', '**/dist/**', '**/dist-app/**', '**/.tmp/**'],
      },
    },
    // 依赖预构建只从界面入口出发，避免扫描构建产物与临时目录。
    optimizeDeps: {
      entries: ['index.html'],
    },
    envPrefix: ['VITE_', 'TAURI_'],
    build: {
      target: process.env.TAURI_PLATFORM === 'windows' ? 'chrome105' : 'safari13',
      minify: !process.env.TAURI_DEBUG ? 'esbuild' : false,
      sourcemap: !!process.env.TAURI_DEBUG,
      rollupOptions: {
        output: {
          manualChunks(id) {
            if (id === MATERIAL_ICONS_RESOLVED_ID || id.includes('material-icon-theme')) {
              return 'material-icons'
            }
            return undefined
          },
        },
      },
    },
  }
})
