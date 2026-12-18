import { useState } from 'react'

export type AvatarProps = { name: string; github?: boolean; size?: 'sm' | 'md' }

const LOGIN = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$/
const IMAGE_PX = 40

const broken = new Set<string>()

const initials = (name: string): string => {
  const parts = name
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean)
    .slice(0, 2)
  return parts.map((p) => p.charAt(0).toUpperCase()).join('') || '?'
}

/** The one mark of an owner or a person: the GitHub picture when `github` is set, the initials otherwise or when it cannot load. */
export const Avatar = ({ name, github = false, size = 'md' }: AvatarProps) => {
  const [, retry] = useState(0)
  const image = github && LOGIN.test(name) && !broken.has(name)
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
