import { useId, useState, type KeyboardEvent, type Ref } from 'react'
import { Icon } from './Icon'
import { Kbd } from './Kbd'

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

const LIMIT = 50

export const Combobox = ({
  label,
  placeholder,
  options,
  onSelect,
  inputRef,
  hint,
  emptyText,
}: ComboboxProps) => {
  const uid = useId()
  const listId = `${uid}-list`
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const q = query.trim().toLowerCase()
  const shown = options.filter((o) => o.label.toLowerCase().includes(q)).slice(0, LIMIT)
  const current = shown[Math.min(active, shown.length - 1)]

  const close = () => {
    setOpen(false)
    setQuery('')
    setActive(0)
  }
  const choose = (value: string) => {
    onSelect(value)
    close()
  }
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setOpen(true)
      const step = e.key === 'ArrowDown' ? 1 : -1
      setActive((i) => Math.max(0, Math.min(shown.length - 1, i + step)))
    } else if (e.key === 'Enter' && open && current) {
      e.preventDefault()
      choose(current.value)
    } else if (e.key === 'Escape') {
      close()
      e.currentTarget.blur()
    }
  }

  return (
    <div className="combo">
      <label className="search-field combo-field">
        <Icon name="search" />
        <span className="visually-hidden">{label}</span>
        <input
          ref={inputRef}
          type="text"
          role="combobox"
          aria-expanded={open}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={open && current ? `${uid}-${current.value}` : undefined}
          autoComplete="off"
          spellCheck={false}
          placeholder={placeholder}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
            setActive(0)
            setOpen(true)
          }}
          onFocus={() => setOpen(true)}
          onBlur={close}
          onKeyDown={onKey}
        />
        {hint ? <Kbd>{hint}</Kbd> : null}
      </label>
      {open ? (
        <ul className="combo-list" role="listbox" id={listId} aria-label={label}>
          {shown.length === 0 ? (
            <li className="combo-empty" role="presentation">
              {emptyText}
            </li>
          ) : (
            shown.map((o) => (
              <li
                key={o.value}
                id={`${uid}-${o.value}`}
                role="option"
                aria-selected={o.value === current?.value}
                className={o.value === current?.value ? 'combo-option is-active' : 'combo-option'}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => choose(o.value)}
              >
                {o.label}
              </li>
            ))
          )}
        </ul>
      ) : null}
    </div>
  )
}
