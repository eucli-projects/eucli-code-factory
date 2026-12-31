import assert from 'node:assert/strict'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import test from 'node:test'
import {
  allReferencedSvgStems,
  resolveFileEntryIcon,
  svgToDataUri,
} from './fileIconModel.ts'

void test('常见编程语言与框架源码文件映射到对应的 VS Code Material 图标', () => {
  const cases: [string, string][] = [
    ['index.js', 'javascript'],
    ['Widget.jsx', 'react'],
    ['main.ts', 'typescript'],
    ['App.tsx', 'react_ts'],
    ['global.d.ts', 'typescript-def'],
    ['route.test.ts', 'test-ts'],
    ['route.property.test.ts', 'test-ts'],
    ['main.go', 'go'],
    ['go.mod', 'go-mod'],
    ['lib.rs', 'rust'],
    ['script.py', 'python'],
    ['styles.css', 'css'],
    ['index.html', 'html'],
    ['schema.sql', 'database'],
    ['deploy.sh', 'console'],
    ['setup.ps1', 'powershell'],
    ['package.json', 'nodejs'],
    ['tsconfig.json', 'tsconfig'],
    ['vite.config.ts', 'vite'],
    ['Dockerfile', 'docker'],
    ['Makefile', 'makefile'],
    ['.gitignore', 'git'],
  ]
  for (const [name, expected] of cases) {
    const resolved = resolveFileEntryIcon({ name, kind: 'file', themeMode: 'dark' })
    assert.equal(resolved.iconId, expected, `${name} 应映射为 ${expected}，实际为 ${resolved.iconId}`)
    assert.ok(resolved.svgStem.length > 0)
  }
})

void test('文档、ENV、密钥与密码证书类文件均有专属图标', () => {
  const cases: [string, string][] = [
    ['README.md', 'readme'],
    ['CHANGELOG.md', 'changelog'],
    ['LICENSE', 'license'],
    ['manual.pdf', 'pdf'],
    ['spec.docx', 'word'],
    ['sheet.xlsx', 'table'],
    ['notes.txt', 'document'],
    ['.env', 'tune'],
    ['.env.local', 'tune'],
    ['.env.production', 'tune'],
    ['.env.staging.custom', 'tune'],
    ['server.key', 'key'],
    ['cert.pem', 'key'],
    ['ca.crt', 'certificate'],
    ['.htpasswd', 'key'],
    ['vault.gpg', 'key'],
    ['token.secret', 'key'],
    ['id_rsa', 'key'],
    ['id_ed25519', 'key'],
  ]
  for (const [name, expected] of cases) {
    const resolved = resolveFileEntryIcon({ name, kind: 'file', themeMode: 'light' })
    assert.equal(resolved.iconId, expected, `${name} 应映射为 ${expected}，实际为 ${resolved.iconId}`)
  }
})

void test('目录根据名称与展开态切换对应文件夹图标，并支持子模块与浅/深色主题变体', () => {
  assert.equal(resolveFileEntryIcon({ name: 'src', kind: 'dir', expanded: false }).iconId, 'folder-src')
  assert.equal(resolveFileEntryIcon({ name: 'src', kind: 'dir', expanded: true }).iconId, 'folder-src-open')
  assert.equal(resolveFileEntryIcon({ name: 'docs', kind: 'dir', expanded: false }).iconId, 'folder-docs')
  assert.equal(resolveFileEntryIcon({ name: '.github', kind: 'dir', expanded: false }).iconId, 'folder-github')
  assert.equal(resolveFileEntryIcon({ name: 'unknown_dir_xyz', kind: 'dir', expanded: false }).iconId, 'folder')
  assert.equal(resolveFileEntryIcon({ name: 'unknown_dir_xyz', kind: 'dir', expanded: true }).iconId, 'folder-open')
  assert.equal(resolveFileEntryIcon({ name: 'submod', kind: 'submodule' }).iconId, 'folder-git')

  // 浅色主题自动使用 Material Icon Theme 官方 light 变体
  assert.equal(resolveFileEntryIcon({ name: 'Cargo.toml', kind: 'file', themeMode: 'light' }).iconId, 'toml_light')
  assert.equal(resolveFileEntryIcon({ name: 'Cargo.toml', kind: 'file', themeMode: 'dark' }).iconId, 'toml')
  assert.equal(resolveFileEntryIcon({ name: 'pnpm-lock.yaml', kind: 'file', themeMode: 'light' }).iconId, 'pnpm_light')
  assert.equal(resolveFileEntryIcon({ name: 'pnpm-lock.yaml', kind: 'file', themeMode: 'dark' }).iconId, 'pnpm')
})

void test('相对路径、大小写与原型链保留字文件名都能安全解析', () => {
  assert.equal(resolveFileEntryIcon({ name: 'src/pages/App.tsx', kind: 'file' }).iconId, 'react_ts')
  assert.equal(resolveFileEntryIcon({ name: 'SRC\\MAIN.GO', kind: 'file' }).iconId, 'go')
  for (const dangerous of ['constructor', 'toString', 'valueOf', '__proto__', 'hasOwnProperty']) {
    const fileRes = resolveFileEntryIcon({ name: dangerous, kind: 'file' })
    const dirRes = resolveFileEntryIcon({ name: dangerous, kind: 'dir' })
    assert.equal(typeof fileRes.svgStem, 'string')
    assert.equal(typeof dirRes.svgStem, 'string')
    assert.equal(fileRes.iconId, 'file')
    assert.equal(dirRes.iconId, 'folder')
  }
})

void test('svgToDataUri 输出合法 UTF-8 SVG Data URI', () => {
  const uri = svgToDataUri('<svg viewBox="0 0 24 24"><path d="M0 0h24"/></svg>')
  assert.ok(uri.startsWith('data:image/svg+xml;charset=utf-8,'))
  assert.ok(decodeURIComponent(uri.slice('data:image/svg+xml;charset=utf-8,'.length)).includes('<svg'))
})

void test('契约校验：manifest 引用的全部图标文件在 material-icon-theme/icons 中 100% 真实存在', () => {
  const require = createRequire(import.meta.url)
  const pkgDir = path.dirname(require.resolve('material-icon-theme/package.json'))
  const iconsDir = path.join(pkgDir, 'icons')
  const stems = allReferencedSvgStems()
  assert.ok(stems.length > 500, `应包含数百个官方图标定义，实际只有 ${stems.length}`)
  const missing = stems.filter(stem => !fs.existsSync(path.join(iconsDir, `${stem}.svg`)))
  assert.deepEqual(missing, [], `存在缺失的图标 SVG 文件：${missing.slice(0, 10).join(', ')}`)
})
