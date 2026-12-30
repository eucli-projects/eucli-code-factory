import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { assertSafeColorValue, formatCssColor, parseCssColor, wcagContrast } from './colorMath.ts'
import { buildRootThemeCss, deriveThemeTokens, getThemeTokens, themeCssVariables } from './derive.ts'
import {
  cloneColorThemeDraft,
  defaultColorThemeSettings,
  isColorThemePresetDirty,
  materializeColorThemePreset,
  normalizeColorThemePreset,
  normalizeColorThemeSettings,
  parseColorThemePresetImport,
  removeCustomColorThemePreset,
  resolveColorThemePreset,
  serializeColorThemePreset,
} from './model.ts'
import { COLOR_THEME_BUILTIN_PRESETS, DEFAULT_COLOR_THEME_PRESET } from './presets.ts'

const SRC_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')

function collectSourceFiles(dir: string, ext: string): string[] {
  const results: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      results.push(...collectSourceFiles(full, ext))
    } else if (entry.isFile() && entry.name.endsWith(ext)) {
      results.push(full)
    }
  }
  return results.sort()
}

void test('src 下全部 CSS 样式文件零硬编码色值（全部颜色经 src/theme/presets.ts 语义变量注入）', () => {
  const cssFiles = collectSourceFiles(SRC_DIR, '.css')
  assert.ok(cssFiles.length >= 2)
  const findings: string[] = []
  for (const file of cssFiles) {
    const css = fs.readFileSync(file, 'utf8')
    const stripped = css.replace(/\/\*[\s\S]*?\*\//g, '')
    const hardcoded = stripped.match(/#[0-9a-fA-F]{3,8}\b|rgba?\s*\(/g) ?? []
    for (const token of hardcoded) {
      findings.push(`${path.relative(SRC_DIR, file)}: ${token}`)
    }
  }
  assert.deepEqual(findings, [])
})

void test('src 下全部 CSS 样式文件仅引用已定义的 --cc-* 语义令牌（杜绝静默失效的旧变量名）', () => {
  const cssFiles = collectSourceFiles(SRC_DIR, '.css')
  const tsxFiles = collectSourceFiles(SRC_DIR, '.tsx')
  const defined = new Set<string>(Object.keys(themeCssVariables(getThemeTokens(DEFAULT_COLOR_THEME_PRESET))))

  for (const file of cssFiles) {
    const css = fs.readFileSync(file, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
    for (const match of css.matchAll(/(--cc-[a-z0-9-]+)\s*:/g)) {
      defined.add(match[1])
    }
  }
  for (const file of tsxFiles) {
    const tsx = fs.readFileSync(file, 'utf8')
    for (const match of tsx.matchAll(/['"](--cc-[a-z0-9-]+)['"]/g)) {
      defined.add(match[1])
    }
  }

  const undefinedRefs: string[] = []
  for (const file of cssFiles) {
    const css = fs.readFileSync(file, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
    const badInFile = new Set<string>()
    for (const match of css.matchAll(/var\(\s*(--cc-[a-z0-9-]+)/g)) {
      if (!defined.has(match[1])) badInFile.add(match[1])
    }
    for (const token of [...badInFile].sort()) {
      undefinedRefs.push(`${path.relative(SRC_DIR, file)}: ${token}`)
    }
  }
  assert.deepEqual(undefinedRefs, [])
})

void test('全部内置预设标识唯一、默认无线条（border 透明）且正文与代码块均满足 WCAG AA 对比度', () => {
  assert.equal(DEFAULT_COLOR_THEME_PRESET.id, 'rose-pine-dawn')
  assert.ok(COLOR_THEME_BUILTIN_PRESETS.length >= 17)
  const ids = new Set(COLOR_THEME_BUILTIN_PRESETS.map(item => item.id))
  const names = new Set(COLOR_THEME_BUILTIN_PRESETS.map(item => item.name))
  assert.equal(ids.size, COLOR_THEME_BUILTIN_PRESETS.length)
  assert.equal(names.size, COLOR_THEME_BUILTIN_PRESETS.length)

  for (const expectedId of [
    'catppuccin-latte',
    'rose-pine-dawn',
    'solarized-paper',
    'radix-graphite',
    'nord-night',
    'catppuccin-mocha',
    'everforest-moss',
    'gruvbox-ember',
    'dracula-neon',
    'kanagawa-wave',
  ]) {
    assert.equal(ids.has(expectedId), true, `缺少预期预设 ${expectedId}`)
  }

  for (const preset of COLOR_THEME_BUILTIN_PRESETS) {
    assert.equal(parseCssColor(preset.baseColors.border)?.a, 0, `${preset.id} 默认边框透明度应为 0`)
    const normalized = normalizeColorThemePreset(preset, preset.id)
    const tokens = deriveThemeTokens(normalized.baseColors, normalized.mode)
    assert.equal(parseCssColor(tokens.border)?.a, 0)
    assert.equal(parseCssColor(tokens.borderStrong)?.a, 0)
    assert.ok(wcagContrast(tokens.text, tokens.canvas) >= 4.5, `${preset.id} 正文对比度不足`)
    assert.ok(wcagContrast(tokens.codeText, tokens.codeBg) >= 4.5, `${preset.id} 代码对比度不足`)
    assert.ok(wcagContrast(tokens.textOnAccent, tokens.accent) >= 3, `${preset.id} 主色按钮对比度不足`)
    assert.equal(getThemeTokens(normalized), getThemeTokens(normalized))
    const rootCss = buildRootThemeCss(normalized)
    assert.ok(rootCss.includes(`color-scheme: ${normalized.mode};`))
    assert.ok(rootCss.includes(`--cc-accent: ${tokens.accent};`))
  }
})

void test('编辑内置预设保存时生成自定义副本，原内置预设保持不变；自定义预设原地更新并可删除', () => {
  const initial = defaultColorThemeSettings()
  const draft = cloneColorThemeDraft(initial)
  assert.equal(isColorThemePresetDirty(initial, draft, DEFAULT_COLOR_THEME_PRESET.id), false)

  draft.presets[0] = {
    ...draft.presets[0],
    baseColors: { ...draft.presets[0].baseColors, primary: '#0ea5e9' },
  }
  assert.equal(isColorThemePresetDirty(initial, draft, DEFAULT_COLOR_THEME_PRESET.id), true)

  const saved = materializeColorThemePreset(initial, draft, DEFAULT_COLOR_THEME_PRESET.id, () => 'custom-1')
  assert.ok(saved)
  assert.equal(saved.savedPreset.id, 'custom-1')
  assert.ok(saved.savedPreset.name.includes('副本'))
  assert.equal(saved.settings.activePresetId, 'custom-1')
  assert.equal(saved.settings.customPresets.length, 1)
  assert.equal(resolveColorThemePreset(initial).baseColors.primary, DEFAULT_COLOR_THEME_PRESET.baseColors.primary)

  const updatedDraft = cloneColorThemeDraft(saved.settings)
  const customIdx = updatedDraft.presets.findIndex(item => item.id === 'custom-1')
  updatedDraft.presets[customIdx] = {
    ...updatedDraft.presets[customIdx],
    name: '海盐蓝',
  }
  const updated = materializeColorThemePreset(saved.settings, updatedDraft, 'custom-1', () => 'unused')
  assert.equal(updated?.savedPreset.id, 'custom-1')
  assert.equal(updated?.savedPreset.name, '海盐蓝')

  const afterDelete = removeCustomColorThemePreset(updated!.settings, 'custom-1')
  assert.deepEqual(afterDelete.customPresets, [])
  assert.equal(afterDelete.activePresetId, DEFAULT_COLOR_THEME_PRESET.id)
})

void test('JSON 导出与导入无损往返，且拒绝渐变或脚本等非法 CSS 值', () => {
  const json = serializeColorThemePreset(COLOR_THEME_BUILTIN_PRESETS[1])
  const imported = parseColorThemePresetImport(json, () => 'imp')
  assert.equal(imported.length, 1)
  assert.equal(imported[0].name, COLOR_THEME_BUILTIN_PRESETS[1].name)

  assert.throws(() => assertSafeColorValue('linear-gradient(#000, #fff)', 'primary'))
  assert.throws(() => assertSafeColorValue('url(javascript:alert(1))', 'primary'))
  assert.throws(() => parseColorThemePresetImport('{not-json'))

  const fallback = normalizeColorThemeSettings({
    activePresetId: 'non-existent',
    customPresets: [{ broken: true }],
  })
  assert.equal(fallback.activePresetId, DEFAULT_COLOR_THEME_PRESET.id)
  assert.deepEqual(fallback.customPresets, [])

  const rgba = parseCssColor('rgba(25, 118, 210, 0.5)')
  assert.deepEqual(rgba, { r: 25, g: 118, b: 210, a: 0.5 })
  assert.equal(formatCssColor(rgba!), 'rgba(25, 118, 210, 0.5)')
})
