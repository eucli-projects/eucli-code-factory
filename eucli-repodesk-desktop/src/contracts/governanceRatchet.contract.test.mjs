import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

import { ESLint, Linter } from 'eslint'
import tseslint from 'typescript-eslint'

import { governancePlugin, ratchet } from '../../eslint.config.mjs'
import { relativeFile } from '../../scripts/lib/governance-rules.mjs'

const testsDir = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(testsDir, '..', '..')
const srcDir = path.join(appDir, 'src')

// 审计规则 → 棘轮分类。
const auditRules = {
  'governance/no-use-effect': 'useEffect',
  'governance/no-imperative-timer': 'timers',
  'governance/host-import-boundary': 'hostImports',
}

function listSources(dir) {
  const out = []
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) out.push(...listSources(full))
    else if (/\.(ts|tsx)$/.test(entry.name) && entry.name !== 'schema.gen.ts') out.push(full)
  }
  return out
}

// audit 模式让治理规则逐处报告，测试据此得到与 ESLint 规则完全一致的计数。
function auditFile(filename, code, ruleId) {
  const linter = new Linter()
  return linter.verify(
    code,
    [
      {
        files: ['**/*.ts', '**/*.tsx'],
        languageOptions: {
          parser: tseslint.parser,
          parserOptions: { ecmaVersion: 'latest', sourceType: 'module', ecmaFeatures: { jsx: true } },
        },
        plugins: { governance: governancePlugin },
        rules: { [ruleId]: ['error', { audit: true }] },
      },
    ],
    { filename },
  )
}

function currentCounts() {
  const counts = { useEffect: {}, timers: {}, hostImports: {} }
  for (const file of listSources(srcDir)) {
    const rel = relativeFile(appDir, file)
    const code = readFileSync(file, 'utf8')
    for (const [ruleId, category] of Object.entries(auditRules)) {
      const messages = auditFile(file, code, ruleId)
      const fatal = messages.filter(message => message.fatal)
      assert.equal(fatal.length, 0, `${rel} 无法被 ESLint 解析：${fatal.map(m => m.message).join('；')}`)
      const unexpected = messages.filter(message => message.ruleId !== ruleId)
      assert.equal(unexpected.length, 0, `${rel} 的审计规则以外出现消息：${JSON.stringify(unexpected)}`)
      const count = messages.length
      if (count > 0) counts[category][rel] = count
    }
  }
  return counts
}

test('治理棘轮计数只降不升，且基线必须与源码一致', () => {
  const counts = currentCounts()
  for (const category of Object.keys(counts)) {
    const expected = ratchet[category] ?? {}
    const actual = counts[category]
    assert.deepEqual(
      Object.keys(actual).sort(),
      Object.keys(expected).sort(),
      `${category} 的文件清单与棘轮基线不一致：若计数已下降，必须同步收紧 governanceRatchet.json`,
    )
    for (const rel of Object.keys(expected)) {
      assert.equal(
        actual[rel],
        expected[rel],
        `${category} 在 ${rel} 的计数为 ${actual[rel]}，棘轮基线为 ${expected[rel]}：只降不升，下降后请收紧基线`,
      )
    }
  }
  assert.deepEqual(ratchet.hostImports, {}, '业务层不得存在 @tauri-apps 导入；shell/backend/外部链接守卫之外的违规必须清零')
})

async function lintProbe(filePath, code) {
  const eslint = new ESLint({ cwd: appDir })
  const [result] = await eslint.lintText(code, { filePath, warnIgnored: false })
  return result.messages
}

function ruleIds(messages) {
  return messages.map(message => message.ruleId)
}

test('真实 ESLint 红灯：业务文件新增 useEffect 被拦截', async () => {
  const messages = await lintProbe(
    path.join(appDir, 'src', 'app', '__governance_probe__.tsx'),
    [
      "import * as React from 'react'",
      'export function Probe(): JSX.Element {',
      '  React.useEffect(() => { void 0 }, [])',
      '  return <div />',
      '}',
      '',
    ].join('\n'),
  )
  assert.ok(ruleIds(messages).includes('governance/no-use-effect'), `应拦截 useEffect，实际：${JSON.stringify(messages)}`)
})

test('真实 ESLint 红灯：业务文件新增原生命令式定时器被拦截', async () => {
  const messages = await lintProbe(
    path.join(appDir, 'src', 'pages', '__governance_probe__.ts'),
    ['export function probe(): void {', '  setTimeout(() => { void 0 }, 10)', '}', ''].join('\n'),
  )
  assert.ok(
    ruleIds(messages).includes('governance/no-imperative-timer'),
    `应拦截 setTimeout，实际：${JSON.stringify(messages)}`,
  )
})

test('真实 ESLint 红灯：业务文件直接导入 @tauri-apps 被拦截', async () => {
  const messages = await lintProbe(
    path.join(appDir, 'src', 'pages', '__governance_probe__.ts'),
    ["import { invoke } from '@tauri-apps/api/core'", "export const probe = (): Promise<void> => invoke<void>('x')", ''].join(
      '\n',
    ),
  )
  assert.ok(
    ruleIds(messages).includes('governance/host-import-boundary'),
    `应拦截宿主导入，实际：${JSON.stringify(messages)}`,
  )
})

test('受控底层与壳目录不被治理规则误伤', async () => {
  const shellMessages = await lintProbe(
    path.join(appDir, 'src', 'shell', '__governance_probe__.ts'),
    ["import { invoke } from '@tauri-apps/api/core'", "export const probe = (): Promise<void> => invoke<void>('x')", ''].join(
      '\n',
    ),
  )
  assert.equal(
    ruleIds(shellMessages).includes('governance/host-import-boundary'),
    false,
    `壳目录应允许宿主导入：${JSON.stringify(shellMessages)}`,
  )

  const timerMessages = await lintProbe(
    path.join(appDir, 'src', 'hooks', 'usePolling.ts'),
    ['export function probe(): void {', '  setTimeout(() => { void 0 }, 10)', '}', ''].join('\n'),
  )
  assert.equal(
    ruleIds(timerMessages).includes('governance/no-imperative-timer'),
    false,
    `受控底层应允许原生命令式定时器：${JSON.stringify(timerMessages)}`,
  )
})
