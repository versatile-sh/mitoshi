import { useState } from 'react'
import {
  Combobox as Root,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from '@ui-sdk/react/combobox'
import type { ComboboxProps, ComboOption } from '../Combobox'
import { Icon } from '../Icon'
import { Kbd } from '../Kbd'
import type { OpenOnMount } from '../lazy'
import './sdk.css'

export type { ComboboxProps, ComboOption }

const LIMIT = 50

export const Combobox = ({
  label,
  placeholder,
  options,
  onSelect,
  inputRef,
  hint,
  emptyText,
  openOnMount = false,
}: ComboboxProps & OpenOnMount) => {
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(openOnMount)
  const q = query.trim().toLowerCase()
  const shown = options.filter((o) => o.label.toLowerCase().includes(q)).slice(0, LIMIT)
  return (
    <div className="combo" data-slot="combo">
      <Root
        value={null}
        filter={false}
        autoHighlight
        open={open}
        onOpenChange={setOpen}
        query={query}
        onQueryChange={(next, details) => setQuery(details.reason === 'input-change' ? next : '')}
        onValueChange={(next) => {
          if (typeof next === 'string') onSelect(next)
          setQuery('')
        }}
      >
        <div className="search-field combo-field" data-slot="combo-field">
          <Icon name="search" />
          <ComboboxInput
            ref={inputRef}
            autoFocus={openOnMount}
            aria-label={label}
            placeholder={placeholder}
            autoComplete="off"
            spellCheck={false}
            onFocus={() => setOpen(true)}
          />
          {hint ? <Kbd>{hint}</Kbd> : null}
        </div>
        <ComboboxContent>
          <ComboboxEmpty>{emptyText}</ComboboxEmpty>
          <ComboboxList>
            {shown.map((o) => (
              <ComboboxItem key={o.value} value={o.value} label={o.label}>
                {o.label}
              </ComboboxItem>
            ))}
          </ComboboxList>
        </ComboboxContent>
      </Root>
    </div>
  )
}
