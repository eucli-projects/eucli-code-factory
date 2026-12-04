import * as React from 'react'
import type { GitFileChange } from '../../../api/types.ts'

/** 改动种类对应的单字标记与色调。 */
const LABELS: Record<GitFileChange['kind'], { text: string; tone: 'ok' | 'bad' | 'warn' | 'neutral' }> = {
  added: { text: '增', tone: 'ok' },
  deleted: { text: '删', tone: 'bad' },
  modified: { text: '变', tone: 'neutral' },
  renamed: { text: '改', tone: 'neutral' },
  copied: { text: '复', tone: 'neutral' },
  typeChanged: { text: '型', tone: 'neutral' },
  conflicted: { text: '冲', tone: 'warn' },
}

/**
 * KindBadge 是文件改动种类的短标：一个汉字，不占地方。
 *
 * 提交历史与未提交改动两处共用：同一个文件在两处看到的标记应当一致。
 */
export function KindBadge(props: { change: GitFileChange }): JSX.Element {
  const label = LABELS[props.change.kind] ?? { text: '?', tone: 'neutral' as const }
  return <span className={`cc-git-history__kind cc-git-history__kind--${label.tone}`}>{label.text}</span>
}
