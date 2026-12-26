/** 控制台连接模式：builtin 为自动托管内置服务器，external 为外部独立服务器。 */
export type ConnectionMode = 'builtin' | 'external'

/** 控制台后台给界面的连接信息；Key 只有打码值。 */
export type ConnectionView = {
  mode: ConnectionMode
  configured: boolean
  builtinAvailable: boolean
  server: string
  keyMasked: string
  externalServer: string
  externalKeyMasked: string
}
