export type AvatarProps = { name: string; size?: 'sm' | 'md' }

const initials = (name: string): string => {
  const parts = name
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean)
    .slice(0, 2)
  return parts.map((p) => p.charAt(0).toUpperCase()).join('') || '?'
}

export const Avatar = ({ name, size = 'md' }: AvatarProps) => (
  <span className={`avatar avatar-${size}`} aria-hidden>
    {initials(name)}
  </span>
)
