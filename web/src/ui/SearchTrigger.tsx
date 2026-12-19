import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { Icon } from './Icon'
import type { SearchSize } from './SearchField'

export type SearchTriggerProps = Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children' | 'aria-label'> & {
  label: string
  placeholder: string
  size?: SearchSize
  trailing?: ReactNode
}

/** A button dressed as a search field, same height, font, radius and icon as `SearchField`, that opens a palette instead of taking text; `label` names it, `placeholder` is the text shown. */
export const SearchTrigger = ({
  label,
  placeholder,
  size = 'md',
  trailing,
  className,
  type = 'button',
  ...rest
}: SearchTriggerProps) => (
  <button
    type={type}
    className={['search-field', 'search-trigger', className ?? ''].filter(Boolean).join(' ')}
    data-size={size}
    aria-label={label}
    {...rest}
  >
    <Icon name="search" />
    <span className="search-trigger-text truncate">{placeholder}</span>
    {trailing}
  </button>
)
