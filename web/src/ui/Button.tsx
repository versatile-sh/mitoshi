import type { ButtonHTMLAttributes, HTMLAttributes, ReactNode } from 'react'
import { Icon, type IconName } from './Icon'
import { RouteLink } from './RouteLink'

export type ButtonVariant = 'primary' | 'secondary' | 'ghost'

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant
  icon?: IconName
  children?: ReactNode
}

export const Button = ({
  variant = 'secondary',
  icon,
  children,
  className,
  type = 'button',
  ...rest
}: ButtonProps) => (
  <button
    type={type}
    className={['btn', `btn-${variant}`, children ? '' : 'btn-icon', className ?? '']
      .filter(Boolean)
      .join(' ')}
    {...rest}
  >
    {icon ? <Icon name={icon} /> : null}
    {children ? <span className="btn-label">{children}</span> : null}
  </button>
)

export type LinkButtonProps = Omit<HTMLAttributes<HTMLElement>, 'children'> & {
  href: string
  icon?: IconName
  children?: ReactNode
  external?: boolean
  label?: string
  download?: boolean | string
}

const isRoute = (href: string, external: boolean | undefined): boolean => !external && href.startsWith('#')

/** A ghost button that navigates: a router button for `#/` targets, a real link for external and server addresses. */
export const LinkButton = ({ href, icon, children, external, label, download, ...rest }: LinkButtonProps) => {
  const className = ['btn', 'btn-ghost', children ? '' : 'btn-icon'].filter(Boolean).join(' ')
  const body = (
    <>
      {icon ? <Icon name={icon} /> : null}
      {children ? <span className="btn-label">{children}</span> : null}
    </>
  )
  if (isRoute(href, external))
    return (
      <RouteLink to={href} className={className} {...(label ? { 'aria-label': label } : {})} {...rest}>
        {body}
      </RouteLink>
    )
  return (
    <a
      className={className}
      href={href}
      aria-label={label}
      {...(download === undefined ? {} : { download })}
      {...rest}
      {...(external ? { target: '_blank', rel: 'noreferrer noopener' } : {})}
    >
      {body}
    </a>
  )
}
