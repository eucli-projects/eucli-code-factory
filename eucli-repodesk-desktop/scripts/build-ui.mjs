import path from 'node:path'
import process from 'node:process'
import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(__dirname, '..')
const node = process.execPath
const viteBin = path.join(appDir, 'node_modules', 'vite', 'bin', 'vite.js')

function run(command, args) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, { cwd: appDir, stdio: 'inherit', shell: false })
    child.on('error', reject)
    child.on('exit', code => {
      if ((code ?? 0) === 0) resolve()
      else reject(new Error(`${command} ${args.join(' ')} exited with ${code}`))
    })
  })
}

async function main() {
  // 后端三枚二进制（输出至 src-tauri/binaries 与 target/debug）与前端 Vite 构建（输出至 dist）互不重叠，并行执行。
  await Promise.all([
    run(node, [path.join(__dirname, 'build-backend.mjs')]),
    run(node, [viteBin, 'build']),
  ])
  await run(node, [path.join(__dirname, 'build-resources.mjs')])
}

main().catch(error => {
  process.stderr.write(`[build-ui] ${String(error?.message || error)}\n`)
  process.exit(1)
})
