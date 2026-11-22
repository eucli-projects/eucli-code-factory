import fs from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { execFile } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(__dirname, '..')
const openapiFile = path.resolve(appDir, '..', 'eucli-code-factory', 'api', 'openapi.yaml')
const genFile = path.join(appDir, 'src', 'api', 'schema.gen.ts')
// 直接跑本地包的 CLI 入口：node_modules/.bin 下的 .cmd 在 Windows 上不能 execFile 直接启动。
const cli = path.join(appDir, 'node_modules', 'openapi-typescript', 'bin', 'cli.js')
const message = 'src/api/schema.gen.ts 与 ../eucli-code-factory/api/openapi.yaml 不一致：请执行 pnpm gen:api'

function run(command, args) {
  return new Promise((resolve, reject) => {
    execFile(command, args, { cwd: appDir }, (error, stdout, stderr) => {
      if (stdout) process.stdout.write(stdout)
      if (stderr) process.stderr.write(stderr)
      if (error) reject(error)
      else resolve()
    })
  })
}

function normalize(text) {
  return text.replace(/\r\n/g, '\n')
}

async function main() {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'eucli-cf-console-api-'))
  try {
    const tempFile = path.join(dir, 'schema.gen.ts')
    await run(process.execPath, [cli, openapiFile, '-o', tempFile])
    const [generated, committed] = await Promise.all([
      fs.readFile(tempFile, 'utf8'),
      fs.readFile(genFile, 'utf8'),
    ])
    if (normalize(generated) !== normalize(committed)) {
      process.stderr.write(`${message}\n`)
      process.exitCode = 1
      return
    }
    process.stdout.write('接口类型与 openapi.yaml 一致\n')
  } finally {
    await fs.rm(dir, { recursive: true, force: true })
  }
}

main().catch(error => {
  process.stderr.write(`[check-api-types] ${String(error?.message || error)}\n`)
  process.exit(1)
})
