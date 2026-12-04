// 启动配置读取的单测：模板进 git、launch.local.json 被忽略、端口取值与校验。
import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const testsDir = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(testsDir, '..', '..')
const repoRoot = path.resolve(appDir, '..')

test('启动配置模板进 git，本地配置被忽略', () => {
  const example = path.join(appDir, 'launch', 'launch.example.json')
  assert.ok(existsSync(example), 'launch/launch.example.json 必须存在并进 git')

  const gitignore = readFileSync(path.join(repoRoot, '.gitignore'), 'utf8')
  assert.match(gitignore, /eucli-cf-console\/launch\/launch\.local\.json/, '本地启动配置必须被 git 忽略')

  const adapter = readFileSync(path.join(repoRoot, '.dev-tools', 'adapter.toml'), 'utf8')
  assert.match(adapter, /template\s*=\s*"eucli-cf-console\/launch\/launch\.example\.json"/, '适配器应从模板渲染')
  assert.match(adapter, /target\s*=\s*"eucli-cf-console\/launch\/launch\.local\.json"/, '适配器应产出本地配置')
})

test('模板带实例名与端口占位', () => {
  const text = readFileSync(path.join(appDir, 'launch', 'launch.example.json'), 'utf8')
  assert.match(text, /\{\{instance\}\}/, '模板应带 instance 占位')
  assert.match(text, /\{\{port\.web\}\}/, '模板应带 port.web 占位')
})
