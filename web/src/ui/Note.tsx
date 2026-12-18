import type { ReactNode } from 'react'
import { Icon, type IconName } from './Icon'

export type NoteProps = { icon?: IconName; children: ReactNode }

export const Note = ({ icon, children }: NoteProps) => (
  <p className="note">
    {icon ? <Icon name={icon} size={14} /> : null}
    <span>{children}</span>
  </p>
)
