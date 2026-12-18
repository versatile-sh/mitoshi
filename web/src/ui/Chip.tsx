import type { ReactNode } from 'react'
import { Badge } from './Badge'
import { Icon, type IconName } from './Icon'

export type ChipProps = { icon?: IconName; children: ReactNode }

/** A short monospace reference such as a branch or a commit; it truncates instead of growing. */
export const Chip = ({ icon, children }: ChipProps) => (
  <span className="chip">
    {icon ? <Icon name={icon} size={12} /> : null}
    {children}
  </span>
)

export type ChipListProps = { values: string[]; empty?: ReactNode }

/** A wrapping row of monospace badges for a set of names; `empty` stands in when there is none. */
export const ChipList = ({ values, empty }: ChipListProps) =>
  values.length === 0 && empty !== undefined ? (
    <span className="muted">{empty}</span>
  ) : (
    <span className="chip-list">
      {values.map((v, i) => (
        <Badge key={`${i}:${v}`} tone="neutral">
          <span className="mono">{v}</span>
        </Badge>
      ))}
    </span>
  )
