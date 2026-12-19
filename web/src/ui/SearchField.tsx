import type { ReactNode, Ref } from 'react'
import { Icon } from './Icon'

export type SearchSize = 'md' | 'lg'

export type SearchFrameProps = {
  size?: SearchSize
  trailing?: ReactNode
  as?: 'label' | 'div'
  className?: string
  slot?: string
  children: ReactNode
}

/** The chrome every search input shares: the icon, the control in `children`, an optional `trailing` slot (a key hint, a clear button) and the one height, font and radius per `size`. */
export const SearchFrame = ({
  size = 'md',
  trailing,
  as: Tag = 'label',
  className,
  slot,
  children,
}: SearchFrameProps) => (
  <Tag
    className={['search-field', className ?? ''].filter(Boolean).join(' ')}
    data-size={size}
    {...(slot ? { 'data-slot': slot } : {})}
  >
    <Icon name="search" />
    {children}
    {trailing}
  </Tag>
)

export type SearchFieldProps = {
  label: string
  placeholder: string
  value: string
  onChange: (v: string) => void
  inputRef?: Ref<HTMLInputElement>
  size?: SearchSize
  trailing?: ReactNode
}

/** A named search input: `md` is the control height of a toolbar, `lg` the one of a palette; a `trailing` slot makes the frame a div, not a label. */
export const SearchField = ({
  label,
  placeholder,
  value,
  onChange,
  inputRef,
  size = 'md',
  trailing,
}: SearchFieldProps) => (
  <SearchFrame size={size} trailing={trailing} as={trailing ? 'div' : 'label'}>
    <input
      ref={inputRef}
      aria-label={label}
      type="search"
      placeholder={placeholder}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  </SearchFrame>
)
