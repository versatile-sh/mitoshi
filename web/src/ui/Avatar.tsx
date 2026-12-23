import { useContext, useState } from 'react'
import { GitHubPictures } from './GitHubPictures'
import { Icon, type IconName } from './Icon'

export type AvatarSize = 'sm' | 'md'

export type AvatarProps = { size?: AvatarSize } & (
  | { name: string; github?: boolean; icon?: undefined }
  | { icon: IconName; name?: undefined; github?: undefined }
)

const LOGIN = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$/
const IMAGE_PX = 40
const GLYPH_PX: Record<AvatarSize, number> = { sm: 12, md: 14 }

const broken = new Set<string>()

const initials = (name: string): string => {
  const parts = name
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean)
    .slice(0, 2)
  return parts.map((p) => p.charAt(0).toUpperCase()).join('') || '?'
}

/** The one mark of an owner or a person: the GitHub picture when `github` is set, the initials otherwise, when it cannot load and on a GitHub of the company; `icon` draws a glyph in the same tile for something that has no name. */
export const Avatar = ({ name = '', github = false, icon, size = 'md' }: AvatarProps) => {
  const [, retry] = useState(0)
  const pictures = useContext(GitHubPictures)
  if (icon)
    return (
      <span className={`avatar avatar-${size}`} aria-hidden>
        <Icon name={icon} size={GLYPH_PX[size]} />
      </span>
    )
  const image = github && pictures && LOGIN.test(name) && !broken.has(name)
  return (
    <span className={`avatar avatar-${size}`} aria-hidden>
      <span className="avatar-initials">{initials(name)}</span>
      {image ? (
        <img
          className="avatar-img"
          src={`https://github.com/${name}.png?size=${IMAGE_PX}`}
          alt=""
          loading="lazy"
          decoding="async"
          referrerPolicy="no-referrer"
          onError={() => {
            broken.add(name)
            retry((n) => n + 1)
          }}
        />
      ) : null}
    </span>
  )
}
