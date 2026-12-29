// @tauri-apps/api/event 的受控浏览器直连替身。
// 浏览器直连模式没有 Tauri 运行期事件；返回可调用的退订函数，保持壳代码无需分支。

export type UnlistenFn = () => void

export async function listen<T>(
  _eventName: string,
  _handler: (event: { payload: T }) => void,
): Promise<UnlistenFn> {
  return () => {}
}
