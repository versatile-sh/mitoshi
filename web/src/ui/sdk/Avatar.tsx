import { Avatar as Root, AvatarFallback } from '@ui-sdk/react/avatar'
import type { AvatarProps } from '../Avatar'

export type { AvatarProps }

const initials = (name: string): string => {
  const parts = name
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean)
    .slice(0, 2)
  return parts.map((p) => p.charAt(0).toUpperCase()).join('') || '?'
}

export const Avatar = ({ name, size = 'md' }: AvatarProps) => (
  <Root data-size={size} aria-hidden>
    <AvatarFallback aria-hidden>{initials(name)}</AvatarFallback>
  </Root>
)
