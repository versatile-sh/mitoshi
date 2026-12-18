import { useRef, useState, type KeyboardEvent } from 'react'
import { Listbox, ListboxItem, ListboxItemIndicator } from '@ui-sdk/react/listbox'
import { Icon } from '../Icon'
import type { MultiSelectProps } from '../MultiSelect'
import { Popover } from './Popover'

export type { MultiSelectProps }

type PanelProps = Pick<MultiSelectProps, 'label' | 'options' | 'value' | 'onChange'>

const strings = (next: unknown): string[] =>
  Array.isArray(next) ? next.filter((v): v is string => typeof v === 'string') : []

const Panel = ({ label, options, value, onChange }: PanelProps) => {
  const [query, setQuery] = useState('')
  const host = useRef<HTMLDivElement>(null)
  const q = query.trim().toLowerCase()
  const shown = options.filter((o) => !q || o.toLowerCase().includes(q))
  const toList = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key !== 'ArrowDown') return
    e.preventDefault()
    host.current
      ?.querySelector<HTMLElement>('[data-slot="listbox-item"][tabindex="0"], [data-slot="listbox-item"]')
      ?.focus()
  }
  return (
    <div data-slot="pick" ref={host}>
      <label data-slot="pick-search">
        <Icon name="search" />
        <span className="visually-hidden">Filter {label}</span>
        <input
          autoFocus
          type="text"
          autoComplete="off"
          spellCheck={false}
          placeholder={`Filter ${label.toLowerCase()}`}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={toList}
        />
      </label>
      <div data-slot="pick-actions">
        <button type="button" data-slot="pick-link" onClick={() => onChange(shown)}>
          Select shown
        </button>
        <button
          type="button"
          data-slot="pick-link"
          onClick={() => onChange([])}
          disabled={value.length === 0}
        >
          Clear
        </button>
      </div>
      {shown.length === 0 ? (
        <p data-slot="pick-empty">Nothing matches</p>
      ) : (
        <Listbox multiple aria-label={label} value={value} onValueChange={(next) => onChange(strings(next))}>
          {shown.map((o) => (
            <ListboxItem key={o} value={o} label={o}>
              <span data-slot="pick-text" title={o}>
                {o}
              </span>
              <ListboxItemIndicator>
                <Icon name="check" size={14} />
              </ListboxItemIndicator>
            </ListboxItem>
          ))}
        </Listbox>
      )}
    </div>
  )
}

export const MultiSelect = ({ label, options, value, onChange, allLabel = 'All' }: MultiSelectProps) => {
  const first = value[0]
  const summary =
    first === undefined ? allLabel : value.length === 1 ? first : `${first} +${value.length - 1}`
  return (
    <Popover
      label={label}
      triggerClassName={value.length > 0 ? 'chip-btn is-set' : 'chip-btn'}
      trigger={
        <>
          <span className="chip-key">{label}</span>
          <span className="chip-value">{summary}</span>
        </>
      }
    >
      {() => <Panel label={label} options={options} value={value} onChange={onChange} />}
    </Popover>
  )
}
