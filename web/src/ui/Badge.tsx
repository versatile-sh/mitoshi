import type { ReactNode } from 'react'
import type { Conclusion, Severity, Status } from '../model/types'
import { Icon, type IconName } from './Icon'
import { Tip } from './Tip'
import { Tooltip } from './Tooltip'
import { turnsInSight } from './turning'

export type Tone = 'ok' | 'warn' | 'danger' | 'info' | 'neutral' | 'accent'

export const Badge = ({ tone, children, title }: { tone: Tone; children: ReactNode; title?: string }) => {
  const badge = <span className={`badge tone-${tone}`}>{children}</span>
  return title ? <Tip tip={title}>{badge}</Tip> : badge
}

const severityTone: Record<Severity, Tone> = {
  critical: 'danger',
  high: 'danger',
  medium: 'warn',
  low: 'neutral',
  info: 'neutral',
}

export const SeverityBadge = ({ severity }: { severity: Severity }) => (
  <Badge tone={severityTone[severity]}>{severity}</Badge>
)

type StatusLook = { icon: IconName | 'spin'; tone: Tone | 'queued'; label: string }

export const statusLook = (status: Status, conclusion?: Conclusion): StatusLook => {
  if (status === 'in_progress') return { icon: 'spin', tone: 'accent', label: 'Running' }
  if (status === 'waiting') return { icon: 'clock', tone: 'warn', label: 'Waiting for approval' }
  if (status !== 'completed')
    return { icon: 'clock', tone: 'queued', label: status === 'pending' ? 'Pending' : 'Queued' }
  switch (conclusion) {
    case 'success':
      return { icon: 'check', tone: 'ok', label: 'Succeeded' }
    case 'failure':
      return { icon: 'x', tone: 'danger', label: 'Failed' }
    case 'timed_out':
      return { icon: 'x', tone: 'danger', label: 'Timed out' }
    case 'startup_failure':
      return { icon: 'x', tone: 'danger', label: 'Failed to start' }
    case 'action_required':
      return { icon: 'alert', tone: 'warn', label: 'Needs action' }
    case 'stale':
      return { icon: 'clock', tone: 'neutral', label: 'Stale' }
    case 'cancelled':
      return { icon: 'slash', tone: 'neutral', label: 'Cancelled' }
    case 'skipped':
      return { icon: 'skip', tone: 'neutral', label: 'Skipped' }
    default:
      return { icon: 'check', tone: 'neutral', label: 'Completed' }
  }
}

export const StatusIcon = ({
  status,
  conclusion,
  size = 16,
}: {
  status: Status
  conclusion?: Conclusion | undefined
  size?: number
}) => {
  const look = statusLook(status, conclusion)
  return (
    <Tooltip title={look.label}>
      {({ onPointerEnter, onPointerLeave }) => (
        <span
          className={`status-icon tone-${look.tone}`}
          role="img"
          aria-label={look.label}
          onPointerEnter={onPointerEnter}
          onPointerLeave={onPointerLeave}
        >
          {look.icon === 'spin' ? (
            <svg
              ref={turnsInSight}
              className="spin"
              width={size}
              height={size}
              viewBox="0 0 16 16"
              fill="none"
              aria-hidden
            >
              <circle cx="8" cy="8" r="5.5" stroke="currentColor" strokeOpacity="0.25" strokeWidth="1.75" />
              <path
                d="M8 2.5a5.5 5.5 0 015.5 5.5"
                stroke="currentColor"
                strokeWidth="1.75"
                strokeLinecap="round"
              />
            </svg>
          ) : (
            <Icon name={look.icon} size={size} />
          )}
        </span>
      )}
    </Tooltip>
  )
}
