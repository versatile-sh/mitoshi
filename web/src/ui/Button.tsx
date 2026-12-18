import type { AnchorHTMLAttributes, ButtonHTMLAttributes, ReactNode } from 'react'
import { Icon, type IconName } from './Icon'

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

export type LinkButtonProps = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'href' | 'children'> & {
  href: string
  icon?: IconName
  children?: ReactNode
  external?: boolean
  label?: string
}

export const LinkButton = ({ href, icon, children, external, label, ...rest }: LinkButtonProps) => (
  <a
    className={['btn', 'btn-ghost', children ? '' : 'btn-icon'].filter(Boolean).join(' ')}
    href={href}
    aria-label={label}
    {...rest}
    {...(external ? { target: '_blank', rel: 'noreferrer noopener' } : {})}
  >
    {icon ? <Icon name={icon} /> : null}
    {children ? <span className="btn-label">{children}</span> : null}
  </a>
)
