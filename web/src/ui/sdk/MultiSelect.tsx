import { useRef, useState, type KeyboardEvent } from 'react'
import { Listbox, ListboxItem, ListboxItemIndicator } from '@ui-sdk/react/listbox'
import { Icon } from '../Icon'
import type { OpenOnMount } from '../lazy'
import { multiSelectTrigger, optionText, type MultiSelectProps } from '../MultiSelect'
import { Popover } from './Popover'
import './sdk.css'

export type { MultiSelectProps }

type PanelProps = Pick<MultiSelectProps, 'label' | 'options' | 'value' | 'onChange' | 'labels'>

const strings = (next: unknown): string[] =>
  Array.isArray(next) ? next.filter((v): v is string => typeof v === 'string') : []

/** The options of one filter with a check on the ones that are on. */
export const OptionList = ({ label, options, value, onChange, labels }: PanelProps) => (
  <Listbox multiple aria-label={label} value={value} onValueChange={(next) => onChange(strings(next))}>
    {options.map((o) => (
      <ListboxItem key={o} value={o} label={optionText(o, labels)}>
        <span data-slot="pick-text" title={optionText(o, labels)}>
          {optionText(o, labels)}
        </span>
        <ListboxItemIndicator>
          <Icon name="check" size={14} />
        </ListboxItemIndicator>
      </ListboxItem>
    ))}
  </Listbox>
)

/** What a filter chip opens: a box to search its options, two shortcuts and the options. */
export const PickPanel = ({ label, options, value, onChange, labels }: PanelProps) => {
  const [query, setQuery] = useState('')
  const host = useRef<HTMLDivElement>(null)
  const q = query.trim().toLowerCase()
  const shown = options.filter((o) => !q || optionText(o, labels).toLowerCase().includes(q))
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
        <OptionList
          label={label}
          options={shown}
          value={value}
          onChange={onChange}
          {...(labels ? { labels } : {})}
        />
      )}
    </div>
  )
}

export const MultiSelect = ({ openOnMount, ...props }: MultiSelectProps & OpenOnMount) => (
  <Popover label={props.label} {...multiSelectTrigger(props)} {...(openOnMount ? { openOnMount } : {})}>
    {() => (
      <PickPanel
        label={props.label}
        options={props.options}
        value={props.value}
        onChange={props.onChange}
        {...(props.labels ? { labels: props.labels } : {})}
      />
    )}
  </Popover>
)
