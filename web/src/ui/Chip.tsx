import type { ReactNode } from 'react'
import { Badge } from './Badge'
import { Icon, type IconName } from './Icon'
import { Tooltip } from './Tooltip'

type ChipBase = { icon?: IconName; children: ReactNode }

export type ChipProps = ChipBase &
  ({ onRemove?: undefined; removeLabel?: undefined } | { onRemove: () => void; removeLabel: string })

const ChipText = ({ children }: { children: ReactNode }) => (
  <Tooltip title={children} whenCut>
    {(bind) => (
      <span {...bind} className="chip-text truncate">
        {children}
      </span>
    )}
  </Tooltip>
)

/** A short monospace reference such as a branch or a commit; it truncates instead of growing, and then its tooltip says all of it. With `onRemove` it becomes a pill with a remove button named by `removeLabel`. */
export const Chip = ({ icon, children, onRemove, removeLabel }: ChipProps) =>
  onRemove ? (
    <span className="chip is-removable">
      {icon ? <Icon name={icon} size={12} /> : null}
      <ChipText>{children}</ChipText>
      <button type="button" className="chip-x" aria-label={removeLabel} onClick={onRemove}>
        <Icon name="x" size={12} />
      </button>
    </span>
  ) : (
    <span className="chip">
      {icon ? <Icon name={icon} size={12} /> : null}
      <ChipText>{children}</ChipText>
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
