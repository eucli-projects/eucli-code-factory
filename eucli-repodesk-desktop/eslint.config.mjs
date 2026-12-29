import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

import js from '@eslint/js'
import tseslint from 'typescript-eslint'

import { createGovernancePlugin } from './scripts/lib/governance-rules.mjs'

const appDir = path.dirname(fileURLToPath(import.meta.url))
const ratchetPath = path.join(appDir, 'src', 'contracts', 'governanceRatchet.json')

/** 治理棘轮基线，契约测试与规则共用。 */
export const ratchet = JSON.parse(fs.readFileSync(ratchetPath, 'utf8'))

/** 三条中心治理规则。 */
export const governancePlugin = createGovernancePlugin({ appDir, ratchet })

const sourceFiles = ['src/**/*.{ts,tsx}']

export default tseslint.config(
  {
    ignores: [
      'node_modules/**',
      'dist/**',
      'dist-app/**',
      'src-tauri/**',
      'src/api/schema.gen.ts',
      '.tmp/**',
    ],
  },
  {
    files: sourceFiles,
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    plugins: { governance: governancePlugin },
    languageOptions: {
      parserOptions: {
        ecmaVersion: 'latest',
        sourceType: 'module',
        projectService: {
          allowDefaultProject: ['src/*/__governance_probe__.ts', 'src/*/__governance_probe__.tsx'],
        },
        tsconfigRootDir: appDir,
      },
    },
    rules: {
      // 推荐规则基线：空块、悬空 Promise 与未使用变量按仓库约定收紧，允许 _ 前缀显式忽略。
      'no-empty': ['error', { allowEmptyCatch: false }],
      '@typescript-eslint/no-floating-promises': 'error',
      '@typescript-eslint/no-unused-vars': [
        'error',
        { argsIgnorePattern: '^_', varsIgnorePattern: '^_', caughtErrorsIgnorePattern: '^_' },
      ],
      'max-depth': ['error', 4],
      complexity: ['error', 20],
      // 中心治理规则：存量由 governanceRatchet.json 锁定，只降不升。
      'governance/no-use-effect': 'error',
      'governance/no-imperative-timer': 'error',
      'governance/host-import-boundary': 'error',
    },
  },
)
