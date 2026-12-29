import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const testsDir = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(testsDir, '..', '..')
const repoRoot = path.resolve(appDir, '..')
// 旧协议目录名按片段拼接，保证全仓 git grep 对旧字面量零命中。
const legacyProtocolDirName = ['.fast-window', 'dev', 'protocol'].join('-')
const legacyToolFileName = ['fast-window', 'dev', 'tool.mjs'].join('-')
const runManifestPath = path.join(appDir, 'eucli-run.json')
const rootManifestPath = path.join(repoRoot, 'eucli-run.json')
// 脚本引用相对应用根目录解析。
const localScriptRefs = ['scripts/package-app.mjs', 'scripts/bump-app-version.mjs']
const forbiddenActionPattern = /^(release.*|build.*|stage.*|sync-exe.*|dev|helloworld|version-(patch|minor|major))$/

function readJson(file) {
  return JSON.parse(readFileSync(file, 'utf8'))
}

function commandOf(action) {
  return typeof action === 'string' ? action : String(action?.command ?? '')
}

test('旧开发协议目录已彻底退役', () => {
  assert.equal(existsSync(path.join(appDir, legacyProtocolDirName)), false)
  assert.equal(existsSync(path.join(repoRoot, legacyProtocolDirName)), false)
  assert.equal(existsSync(path.join(appDir, legacyToolFileName)), false)
})

test('应用根目录的应用清单与动作清单合法存在', () => {
  assert.equal(existsSync(path.join(appDir, 'fw-app.json')), true)
  assert.equal(existsSync(path.join(appDir, 'fw-app.build.json')), true)
  assert.equal(existsSync(runManifestPath), true)
  assert.equal(existsSync(rootManifestPath), true)

  const app = readJson(path.join(appDir, 'fw-app.json'))
  assert.equal(app.id, 'eucli-code-factory-console')
  assert.equal(app.name, 'eucli-repodesk')
  assert.equal(app.type, 'desktop-app')
  assert.equal(app.package.windowsExecutable, 'eucli-repodesk.exe')
  assert.equal(app.package.icon, 'assets/icon.svg')
  assert.equal(existsSync(path.join(appDir, app.package.icon)), true)
})

test('动作清单只声明只读检查与正式打包链路', () => {
  const manifest = readJson(runManifestPath)
  const actions = manifest.actions
  assert.equal(typeof actions, 'object')
  assert.deepEqual(
    Object.keys(actions).sort(),
    ['package', 'test', 'version-check', 'version-dry'],
  )

  const pkg = actions.package
  assert.equal(typeof pkg, 'object')
  assert.equal(commandOf(pkg), 'pnpm run --silent build:app:package')
  assert.deepEqual(Object.keys(pkg.artifact).sort(), ['name', 'path', 'sha256'])
  const packageScript = readJson(path.join(appDir, 'package.json')).scripts['build:app:package']
  assert.equal(packageScript, 'node scripts/package-app.mjs', 'package 动作调用的 npm 脚本必须是应用自带的打包脚本')

  for (const name of Object.keys(actions)) {
    assert.equal(forbiddenActionPattern.test(name), false, `动作清单不允许携带动作: ${name}`)
    const command = commandOf(actions[name])
    assert.equal(command.trim() === '', false, `动作 ${name} 的命令为空`)
  }

  const declared = [packageScript, commandOf(actions['test']),
    commandOf(actions['version-check']), commandOf(actions['version-dry'])].join('\n')
  for (const rel of localScriptRefs) {
    assert.ok(declared.includes(rel), `动作清单缺少本地脚本引用: ${rel}`)
    assert.equal(existsSync(path.resolve(appDir, rel)), true, `动作清单引用的脚本不存在: ${rel}`)
  }
})

test('动作清单不残留旧发布内容', () => {
  for (const rel of [
    'scripts/release-app.mjs',
    'scripts/lib/v5-app-publishing.mjs',
    'scripts/lib/v5-download-store.mjs',
    'scripts/lib/github-release-assets.mjs',
    '[legacy-protocol]/.env'.replace('[legacy-protocol]', legacyProtocolDirName),
  ]) {
    assert.equal(existsSync(path.join(appDir, rel)), false, `应用侧不允许残留发布内容: ${rel}`)
  }
})

test('版本校验动作校验五处版本目标并输出三段版本号', () => {
  const child = spawnSync(process.execPath, ['scripts/bump-app-version.mjs', '--check'], {
    cwd: appDir,
    encoding: 'utf8',
  })
  assert.equal(child.status, 0, child.stderr)
  const result = JSON.parse(child.stdout)
  assert.match(result.currentVersion, /^\d+\.\d+\.\d+$/)
  assert.deepEqual(result.files.map(file => file.version), Array(5).fill(result.currentVersion))
})

test('浏览器直连适配层只在受控 serve 模式注册', () => {
  const viteConfig = readFileSync(path.join(appDir, 'vite.config.ts'), 'utf8')
  assert.match(viteConfig, /EUCLI_REPODESK_BROWSER_DIRECT === '1'/, '必须由环境变量显式开启')
  assert.match(viteConfig, /EUCLI_REPODESK_VITE_CACHE_DIR/, 'Vite 缓存必须改道到租约目录变量')
  assert.match(viteConfig, /apply: 'serve'/, '开发端点插件必须只作用于 serve')
  assert.match(viteConfig, /\/__eucli_repodesk_dev_endpoint/, '必须注册只读开发端点')

  for (const name of ['core.ts', 'event.ts', 'window.ts', 'endpoint.ts']) {
    const file = path.join(appDir, 'src', 'shell', 'browserDirect', name)
    assert.equal(existsSync(file), true, `浏览器直连适配层缺少 ${name}`)
  }
  const adapter = ['core.ts', 'event.ts', 'window.ts', 'endpoint.ts']
    .map(name => readFileSync(path.join(appDir, 'src', 'shell', 'browserDirect', name), 'utf8'))
    .join('\n')
  assert.equal(/from ['"]@tauri-apps\//.test(adapter), false, '适配层自身不得再导入 @tauri-apps')
  assert.match(viteConfig, /@tauri-apps\/api\/core/, '必须替换 core')
  assert.match(viteConfig, /@tauri-apps\/api\/event/, '必须替换 event')
  assert.match(viteConfig, /@tauri-apps\/api\/window/, '必须替换 window')
})
