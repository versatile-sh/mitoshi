import type { KeyboardEvent, ReactNode } from 'react'
import { Icon, type IconName } from './Icon'
import { RouteLink } from './RouteLink'

export type MenuProps = { label: string; children: ReactNode }

const KEYS = new Set(['ArrowDown', 'ArrowUp', 'Home', 'End'])

const move = (e: KeyboardEvent<HTMLDivElement>): void => {
  if (!KEYS.has(e.key)) return
  const items = [...e.currentTarget.querySelectorAll<HTMLElement>('[role="menuitem"]')]
  if (items.length === 0) return
  e.preventDefault()
  const at = items.findIndex((el) => el === document.activeElement)
  const last = items.length - 1
  const to =
    e.key === 'Home'
      ? 0
      : e.key === 'End'
        ? last
        : e.key === 'ArrowDown'
          ? at >= last
            ? 0
            : at + 1
          : at <= 0
            ? last
            : at - 1
  items[to]?.focus()
}

/** A vertical list of actions; Arrow keys, Home and End move focus between its items. */
export const Menu = ({ label, children }: MenuProps) => (
  <div className="menu" role="menu" aria-label={label} onKeyDown={move}>
    {children}
  </div>
)

type MenuItemBase = {
  icon?: IconName
  trailing?: ReactNode
  active?: boolean
  disabled?: boolean
  children: ReactNode
}

export type MenuItemProps = MenuItemBase &
  (
    | { onSelect: () => void; to?: undefined; href?: undefined }
    | { to: string; onSelect?: () => void; href?: undefined }
    | { href: string; onSelect?: () => void; to?: undefined }
  )

/** One action of a `Menu`: a button with `onSelect` (`disabled` greys it out), a router link with `to`, or an external link with `href` that opens in a new tab. */
export const MenuItem = ({
  icon,
  trailing,
  active = false,
  disabled = false,
  children,
  onSelect,
  to,
  href,
}: MenuItemProps) => {
  const className = active ? 'menu-item is-active' : 'menu-item'
  const body = (
    <>
      {icon ? <Icon name={icon} /> : null}
      <span className="menu-item-label truncate">{children}</span>
      {trailing}
      {href && icon !== 'external' ? <Icon name="external" size={12} /> : null}
    </>
  )
  if (to !== undefined)
    return (
      <RouteLink
        role="menuitem"
        className={className}
        to={to}
        current={active}
        {...(onSelect ? { onNavigate: onSelect } : {})}
      >
        {body}
      </RouteLink>
    )
  if (href !== undefined)
    return (
      <a
        role="menuitem"
        className={className}
        href={href}
        aria-current={active ? 'page' : undefined}
        target="_blank"
        rel="noreferrer noopener"
        onClick={onSelect}
      >
        {body}
      </a>
    )
  return (
    <button
      type="button"
      role="menuitem"
      className={className}
      aria-current={active ? 'page' : undefined}
      disabled={disabled}
      onClick={onSelect}
    >
      {body}
    </button>
  )
}
