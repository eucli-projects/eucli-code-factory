import path from 'node:path'

/**
 * 三条中心治理规则的实现，供 eslint.config.mjs 与棘轮契约测试共用。
 * 规则只做语法层判定：useEffect、前端原生命令式定时器、业务层宿主导入。
 * 存量上限记在 src/contracts/governanceRatchet.json，只降不升。
 */

/** 受控底层：这些文件允许使用原生命令式定时器。 */
export const TIMER_EXEMPT = [
  'src/backend/directClient.ts',
  'src/hooks/usePolling.ts',
  'src/hooks/useGitData.ts',
  'src/shell/useWindowActive.ts',
]

/** 宿主导入白名单：只有壳、后台连接与外部链接守卫可以直连 Tauri。 */
export function hostImportAllowed(rel) {
  return rel.startsWith('src/shell/') || rel.startsWith('src/backend/') || rel === 'src/externalLinkGuard.ts'
}

/** 相对应用根目录、以 / 分隔的文件路径。 */
export function relativeFile(appDir, filename) {
  return path.relative(appDir, filename).split(path.sep).join('/')
}

const auditOptionSchema = [
  {
    type: 'object',
    properties: { audit: { type: 'boolean' } },
    additionalProperties: false,
  },
]

function calleeName(callee) {
  if (callee.type === 'Identifier') return callee.name
  if (callee.type === 'MemberExpression' && !callee.computed && callee.property.type === 'Identifier') {
    return callee.property.name
  }
  return ''
}

/**
 * 生成“调用某函数不得超过存量上限”的规则。
 * audit 选项供契约测试逐个计数，正式 lint 只报告超出上限的调用。
 */
function callLimitRule({ appDir, ratchet, category, targets, messages, exempt = [] }) {
  return {
    meta: {
      type: 'problem',
      docs: { description: messages.description },
      schema: auditOptionSchema,
      messages,
    },
    create(context) {
      const rel = relativeFile(appDir, context.filename)
      if (exempt.includes(rel)) return {}
      const audit = context.options[0]?.audit === true
      const limit = audit ? Number.POSITIVE_INFINITY : (ratchet[category]?.[rel] ?? 0)
      let count = 0
      return {
        CallExpression(node) {
          if (!targets.includes(calleeName(node.callee))) return
          count += 1
          if (audit) {
            context.report({ node, messageId: 'audit', data: { file: rel } })
          } else if (count > limit) {
            context.report({ node, messageId: 'over', data: { file: rel, limit } })
          }
        },
      }
    },
  }
}

/**
 * 生成宿主导入隔离规则：白名单之外的文件只要导入 @tauri-apps/** 就报错。
 * audit 选项供契约测试逐个计数。
 */
function hostImportRule({ appDir, messages }) {
  return {
    meta: {
      type: 'problem',
      docs: { description: messages.description },
      schema: auditOptionSchema,
      messages,
    },
    create(context) {
      const rel = relativeFile(appDir, context.filename)
      const audit = context.options[0]?.audit === true
      let count = 0
      const check = node => {
        const source = node.source?.value
        if (typeof source !== 'string' || !source.startsWith('@tauri-apps/')) return
        if (hostImportAllowed(rel)) return
        count += 1
        context.report({ node, messageId: audit ? 'audit' : 'over', data: { file: rel } })
      }
      return {
        ImportDeclaration: check,
        ExportNamedDeclaration: check,
        ExportAllDeclaration: check,
      }
    },
  }
}

/** 按应用根目录与棘轮基线创建治理插件。 */
export function createGovernancePlugin({ appDir, ratchet }) {
  return {
    meta: { name: 'governance' },
    rules: {
      'no-use-effect': callLimitRule({
        appDir,
        ratchet,
        category: 'useEffect',
        targets: ['useEffect'],
        messages: {
          description: '业务层禁止新增 useEffect：副作用应下沉到 hooks 或后台连接生命周期',
          over: '{{file}} 的 useEffect 已超出治理棘轮上限（{{limit}} 处）：请把副作用下沉到 src/hooks/ 或 src/backend/ 的连接生命周期；确需保留时必须先收紧 src/contracts/governanceRatchet.json',
          audit: '{{file}} 存在一处 useEffect',
        },
      }),
      'no-imperative-timer': callLimitRule({
        appDir,
        ratchet,
        category: 'timers',
        targets: ['setTimeout', 'setInterval'],
        exempt: TIMER_EXEMPT,
        messages: {
          description: '业务层禁止前端原生命令式定时器：改用轮询 hook、长轮询或事件驱动',
          over: '{{file}} 的原生定时器已超出治理棘轮上限（{{limit}} 处）：请改用 src/hooks/usePolling.ts、useGitData.ts 的长轮询或显式事件；受控底层之外不得新增',
          audit: '{{file}} 存在一处原生定时器',
        },
      }),
      'host-import-boundary': hostImportRule({
        appDir,
        messages: {
          description: '宿主导入隔离：只有 src/shell/**、src/backend/** 与 src/externalLinkGuard.ts 可以导入 @tauri-apps/**',
          over: '{{file}} 不得直接导入 @tauri-apps/**：业务代码请经 src/shell/shell.ts 收口，或在 src/shell/、src/backend/ 中实现',
          audit: '{{file}} 存在一处 @tauri-apps 导入',
        },
      }),
    },
  }
}
