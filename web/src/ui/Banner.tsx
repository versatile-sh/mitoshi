import type { ReactNode } from 'react'
import { Button } from './Button'
import { Icon, type IconName } from './Icon'

export type BannerTone = 'warn' | 'danger' | 'info'

export type BannerProps = { tone: BannerTone; icon?: IconName; onDismiss?: () => void; children: ReactNode }

export const Banner = ({ tone, icon = 'alert', onDismiss, children }: BannerProps) => (
  <div className={`banner tone-${tone}`} role="status">
    <Icon name={icon} size={14} />
    <p className="banner-text">{children}</p>
    {onDismiss ? <Button variant="ghost" icon="x" aria-label="Dismiss" onClick={onDismiss} /> : null}
  </div>
)
