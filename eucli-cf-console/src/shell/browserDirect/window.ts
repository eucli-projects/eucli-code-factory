// @tauri-apps/api/window 的受控浏览器直连替身。
// 浏览器直连模式没有系统窗口，也没有桌面焦点；页面本身可见即视为在前台，
// 这样长轮询与窗口活跃判断在无头验证中保持正常语义。

type UnlistenFn = () => void

function listenDom(target: Window, event: string, handler: () => void): UnlistenFn {
  target.addEventListener(event, handler)
  return () => target.removeEventListener(event, handler)
}

/** 返回与 Tauri Window 同名的最小窗口对象；只覆盖界面实际调用的方法。 */
export function getCurrentWindow() {
  return {
    startDragging: async (): Promise<void> => {},
    minimize: async (): Promise<void> => {},
    toggleMaximize: async (): Promise<void> => {},
    isVisible: async (): Promise<boolean> => document.visibilityState !== 'hidden',
    isMinimized: async (): Promise<boolean> => false,
    // 无头浏览器没有系统焦点；页面在验证中始终视为前台。
    isFocused: async (): Promise<boolean> => true,
    onFocusChanged: async (handler: (event: { payload: boolean }) => void): Promise<UnlistenFn> => {
      const offIn = listenDom(window, 'focus', () => handler({ payload: true }))
      const offOut = listenDom(window, 'blur', () => handler({ payload: false }))
      return () => {
        offIn()
        offOut()
      }
    },
    onResized: async (handler: (event: { payload: { width: number; height: number } }) => void): Promise<UnlistenFn> =>
      listenDom(window, 'resize', () => handler({ payload: { width: window.innerWidth, height: window.innerHeight } })),
  }
}
