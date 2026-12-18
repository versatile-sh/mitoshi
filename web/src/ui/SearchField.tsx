import type { Ref } from 'react'
import { Icon } from './Icon'

export type SearchFieldProps = {
  label: string
  placeholder: string
  value: string
  onChange: (v: string) => void
  inputRef?: Ref<HTMLInputElement>
}

export const SearchField = ({ label, placeholder, value, onChange, inputRef }: SearchFieldProps) => (
  <label className="search-field">
    <Icon name="search" />
    <span className="visually-hidden">{label}</span>
    <input
      ref={inputRef}
      type="search"
      placeholder={placeholder}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  </label>
)
