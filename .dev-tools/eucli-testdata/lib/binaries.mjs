// 生成器需要的真实产物：eucli-rdd、eucli-rd、eucli-rd-testdata 与同目录的 Git 视图子进程。
//
// EUCLI_TESTDATA_BIN_DIR 指向已备好的产物目录时直接复用（验证租约内就是这样注入的）；
// 没有覆盖时按仓库源码新鲜度按需构建，产物落在系统临时目录，不写源码树。
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { ensureBinaries } from '../../general-verification-tools/lib/binaries.mjs'

const REQUIRED = ['eucliRdd', 'eucliRd', 'testdata', 'gitview']
const EXE = process.platform === 'win32' ? '.exe' : ''

/** 返回一套可用的产物路径表；缺任何一项都立即失败。 */
export function resolveBinaries(repoRoot) {
  const override = String(process.env.EUCLI_TESTDATA_BIN_DIR || '').trim()
  const paths = override
    ? fromDirectory(override)
    : ensureBinaries(repoRoot, { skipBuild: process.env.EUCLI_TESTDATA_SKIP_BUILD === '1' })
  for (const key of REQUIRED) {
    if (!paths[key] || !fs.existsSync(paths[key])) {
      throw new Error(`缺少生成器需要的产物 ${key}：${paths[key] || '<未定义>'}；请先构建或检查 EUCLI_TESTDATA_BIN_DIR`)
    }
  }
  return paths
}

function fromDirectory(dir) {
  const resolved = path.resolve(dir)
  return {
    dir: resolved,
    eucliRdd: path.join(resolved, `eucli-rdd${EXE}`),
    eucliRd: path.join(resolved, `eucli-rd${EXE}`),
    consoleBackend: path.join(resolved, `eucli-repodesk-backend${EXE}`),
    testdata: path.join(resolved, `eucli-rd-testdata${EXE}`),
    gitview: path.join(resolved, `eucli-rdd-gitview${EXE}`),
  }
}
