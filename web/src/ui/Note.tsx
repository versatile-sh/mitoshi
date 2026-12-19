import type { ReactNode } from 'react'
import { Icon, type IconName } from './Icon'

export type NoteProps = { icon?: IconName; tone?: 'danger' | 'warn'; action?: ReactNode; children: ReactNode }

/** A one-line inline remark inside a panel; a tone marks a partial failure and the action offers its fix. */
export const Note = ({ icon, tone, action, children }: NoteProps) => (
  <p className={tone ? `note tone-${tone}` : 'note'} role={tone ? 'status' : undefined}>
    {icon ? <Icon name={icon} size={14} /> : null}
    <span className="note-text">{children}</span>
    {action}
  </p>
)
