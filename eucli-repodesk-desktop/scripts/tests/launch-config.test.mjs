// 启动配置读取的单测：模板进 git、launch.local.json 被忽略、示例为合法静态 JSON。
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
  assert.match(gitignore, /eucli-repodesk-desktop\/launch\/launch\.local\.json/, '本地启动配置必须被 git 忽略')
})

test('示例配置为合法 JSON 且不含旧模板占位符', () => {
  const text = readFileSync(path.join(appDir, 'launch', 'launch.example.json'), 'utf8')
  assert.doesNotMatch(text, /\{\{[^}]+\}\}/, '不应残留适配器占位符')
  const parsed = JSON.parse(text)
  assert.equal(typeof parsed.instance, 'string')
  assert.ok(parsed.instance.trim().length > 0)
  assert.equal(typeof parsed.devServerPort, 'number')
  assert.ok(Number.isInteger(parsed.devServerPort) && parsed.devServerPort > 0)
})
