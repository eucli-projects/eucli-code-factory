import type { GitTarget } from '../../../api/types.ts'
import type { SelectOption, SelectOptionBadge } from '../../../ui/selectModel.ts'

/** 把 Git 目标列表转换为结构化下拉选项：主名清爽呈现，状态以柔和胶囊徽标标示。 */
export function buildGitTargetSelectOptions(targets: readonly GitTarget[]): SelectOption[] {
  return targets.map(item => {
    const badges: SelectOptionBadge[] = []
    if (item.main) badges.push({ text: '主分支', tone: 'accent' })
    else if (!item.checkedOut) badges.push({ text: '仅分支', tone: 'neutral' })
    if (item.detached) badges.push({ text: '分离头指针', tone: 'warn' })
    if (item.problem) badges.push({ text: '不可查看', tone: 'danger' })
    return {
      value: item.name,
      label: item.name,
      badges,
      title: item.problem ? `${item.name} · ${item.problem}` : item.name,
    }
  })
}
