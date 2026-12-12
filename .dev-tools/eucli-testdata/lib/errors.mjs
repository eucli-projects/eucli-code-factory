// 参数错误的统一类型：退出码固定为 2，与运行期失败（退出码 1）区分开。
export class UsageError extends Error {
  constructor(message) {
    super(message)
    this.name = 'UsageError'
    this.exitCode = 2
  }
}

/** 条件不成立时抛参数错误。 */
export function requireArgument(condition, message) {
  if (!condition) throw new UsageError(message)
}
