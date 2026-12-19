import type { Ref } from 'react'
import { Kbd } from './Kbd'
import { lazyTrigger, type Gate } from './lazy'
import { SearchFrame } from './SearchField'

export type ComboOption = { value: string; label: string }

export type ComboboxProps = {
  label: string
  placeholder: string
  options: ComboOption[]
  onSelect: (value: string) => void
  inputRef?: Ref<HTMLInputElement>
  hint?: string
  emptyText: string
}

const ComboboxStatic = ({ label, placeholder, inputRef, hint, gate }: ComboboxProps & { gate: Gate }) => (
  <div className="combo" data-slot="combo" {...gate.root}>
    <SearchFrame
      as="div"
      className="combo-field"
      slot="combo-field"
      trailing={hint ? <Kbd>{hint}</Kbd> : null}
    >
      <input
        ref={inputRef}
        type="text"
        role="combobox"
        aria-expanded={false}
        aria-label={label}
        autoComplete="off"
        spellCheck={false}
        placeholder={placeholder}
        onFocus={gate.open}
      />
    </SearchFrame>
  </div>
)

/** A search field with a list of matches under it; the list's chunk loads when the field gets focus. */
export const Combobox = lazyTrigger<ComboboxProps>(
  () => import('./sdk/Combobox').then((m) => m.Combobox),
  ComboboxStatic,
)
