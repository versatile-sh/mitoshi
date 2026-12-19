import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { Icon } from './Icon'

export type ListOptionProps = Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children' | 'aria-pressed'> & {
  selected?: boolean
  detail?: ReactNode
  trailing?: ReactNode
  children: ReactNode
}

/** A full-width row you pick from a list: `selected` marks the chosen one (pressed state, check mark), `detail` adds a second line, `trailing` replaces the check. */
export const ListOption = ({
  selected,
  detail,
  trailing,
  className,
  type = 'button',
  children,
  ...rest
}: ListOptionProps) => (
  <button
    type={type}
    className={['list-option', selected ? 'is-selected' : '', className ?? ''].filter(Boolean).join(' ')}
    {...(selected === undefined ? {} : { 'aria-pressed': selected })}
    {...rest}
  >
    <span className="list-option-label truncate">{children}</span>
    {trailing ?? (selected ? <Icon name="check" size={14} /> : null)}
    {detail ? <span className="list-option-detail truncate">{detail}</span> : null}
  </button>
)
