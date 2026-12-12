import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import { devServerPort } from './scripts/lib/launch-config.mjs'

export default defineConfig({
  clearScreen: false,
  plugins: [react()],
  server: {
    host: '127.0.0.1',
    // 端口取自启动配置（launch/launch.local.json 的 devServerPort），缺省 1443。
    // 多分支各开一个控制台时，由 eucli-cfd 按分支渲染不同的值。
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
  },
})
