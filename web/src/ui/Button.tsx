import type { ButtonHTMLAttributes, HTMLAttributes, MouseEvent, ReactNode } from 'react'
import { isPage } from '../app/route'
import { safeHref } from '../lib/safeHref'
import { Icon, type IconName } from './Icon'
import { RouteLink } from './RouteLink'

export type ButtonVariant = 'primary' | 'secondary' | 'ghost'

type ButtonBase = Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'> & {
  variant?: ButtonVariant
  icon?: IconName
  /** True while what it started goes on: it keeps the focus and its place, and a press does nothing. */
  busy?: boolean
  /** What it says when that takes longer than a moment; it takes no more room than it has at rest. */
  busyLabel?: string
}

/** A button with a visible label, or an icon-only one that must carry an accessible name. */
export type ButtonProps = ButtonBase &
  (
    | { children: ReactNode }
    | { children?: undefined; 'aria-label': string }
    | { children?: undefined; 'aria-labelledby': string }
  )

const wait = (e: MouseEvent<HTMLButtonElement>): void => e.preventDefault()

const Label = ({ children, busyLabel }: { children: ReactNode; busyLabel: string | undefined }) =>
  busyLabel === undefined ? (
    <span className="btn-label">{children}</span>
  ) : (
    <span className="btn-label btn-swap">
      <span>{children}</span>
      <span>{busyLabel}</span>
    </span>
  )

export const Button = ({
  variant = 'secondary',
  icon,
  children,
  className,
  type = 'button',
  busy = false,
  busyLabel,
  ...rest
}: ButtonProps) => (
  <button
    type={type}
    className={['btn', `btn-${variant}`, children ? '' : 'btn-icon', className ?? '']
      .filter(Boolean)
      .join(' ')}
    {...rest}
    {...(busy ? { 'aria-busy': true, 'aria-disabled': true, onClick: wait } : {})}
  >
    {icon ? <Icon name={icon} /> : null}
    {children ? <Label busyLabel={busyLabel}>{children}</Label> : null}
  </button>
)

export type LinkButtonProps = Omit<HTMLAttributes<HTMLElement>, 'children'> & {
  href: string
  icon?: IconName
  children?: ReactNode
  external?: boolean
  apart?: boolean
  anew?: boolean
  label?: string
  variant?: ButtonVariant
  onNavigate?: () => void
  download?: boolean | string
}

/** A button that navigates (ghost unless `variant` says otherwise): through the router to a page of the app, as a real link to an external address and to a file or an answer of the server.
 * `apart` opens a page in a new tab, `anew` loads the app again with it, as after a sign-in. */
export const LinkButton = ({
  href,
  icon,
  children,
  external,
  apart,
  anew,
  label,
  variant = 'ghost',
  download,
  onNavigate,
  ...rest
}: LinkButtonProps) => {
  const className = ['btn', `btn-${variant}`, children ? '' : 'btn-icon'].filter(Boolean).join(' ')
  const body = (
    <>
      {icon ? <Icon name={icon} /> : null}
      {children ? <span className="btn-label">{children}</span> : null}
    </>
  )
  if (!external && !apart && !anew && isPage(href))
    return (
      <RouteLink
        to={href}
        className={className}
        {...(onNavigate ? { onNavigate } : {})}
        {...(label ? { 'aria-label': label } : {})}
        {...rest}
      >
        {body}
      </RouteLink>
    )
  return (
    <a
      className={className}
      href={external ? safeHref(href) : href}
      aria-label={label}
      {...(download === undefined ? {} : { download })}
      {...rest}
      {...(external || apart ? { target: '_blank', rel: 'noreferrer noopener' } : {})}
    >
      {body}
    </a>
  )
}
