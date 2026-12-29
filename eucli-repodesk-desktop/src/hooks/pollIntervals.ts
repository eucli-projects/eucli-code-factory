/**
 * 各页面的轮询间隔（毫秒）：
 * - 总览页（overview）覆盖数十个已登记目录，保持低频并配合手动刷新按钮；
 * - 点进单个仓库（space / gitStatus）后仅针对这 1 个仓库保持正常实时频率，离开即停。
 */
export const POLL = {
  connection: 15_000,
  overview: 60_000,
  space: 2_000,
  tasks: 10_000,
  feedback: 15_000,
  gitStatus: 2_000,
} as const
