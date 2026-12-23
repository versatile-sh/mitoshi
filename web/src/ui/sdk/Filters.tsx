import { useRef, useState, type KeyboardEvent } from 'react'
import {
  filterHint,
  filterHits,
  filterSummary,
  filtersTrigger,
  type FilterField,
  type FiltersProps,
} from '../Filters'
import { Icon } from '../Icon'
import type { OpenOnMount } from '../lazy'
import { NoOption, OptionList, PickPanel, useAsking } from './MultiSelect'
import { Popover } from './Popover'
import './sdk.css'

const STOPS = '[data-slot="pick-field"], [data-slot="listbox-item"]'

type FieldsProps = { fields: FilterField[]; onOpen: (key: string) => void }

const Fields = ({ fields, onOpen }: FieldsProps) => (
  <div data-slot="pick-fields" role="group" aria-label="Filter by">
    {fields.map((f) => (
      <button key={f.key} type="button" data-slot="pick-field" onClick={() => onOpen(f.key)}>
        <span data-slot="pick-text">{f.label}</span>
        <span data-slot="pick-now">{filterSummary(f)}</span>
        <Icon name="chevron-right" size={12} />
      </button>
    ))}
  </div>
)

type PanelProps = Pick<FiltersProps, 'fields' | 'onChange' | 'onClear' | 'looking' | 'onAsk'>

type FirstProps = PanelProps & { onOpen: (key: string) => void }

const First = ({ fields, onChange, onClear, onOpen, looking = false, onAsk }: FirstProps) => {
  const [query, setQuery] = useState('')
  const host = useRef<HTMLDivElement>(null)
  useAsking(onAsk, query)
  const hits = filterHits(fields, query)
  const move = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    if (e.target instanceof Element && e.target.closest('[data-slot="listbox"]')) return
    const stops = [...(host.current?.querySelectorAll<HTMLElement>(STOPS) ?? [])]
    const at = stops.findIndex((s) => s === document.activeElement)
    const next = stops[e.key === 'ArrowDown' ? at + 1 : at - 1]
    if (!next) return
    e.preventDefault()
    next.focus()
  }
  return (
    <div data-slot="pick" ref={host} onKeyDown={move}>
      <label data-slot="pick-search">
        <Icon name="search" />
        <span className="visually-hidden">Find a filter</span>
        <input
          autoFocus
          type="text"
          autoComplete="off"
          spellCheck={false}
          placeholder={filterHint(fields)}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
      </label>
      {query.trim() === '' ? (
        <Fields fields={fields} onOpen={onOpen} />
      ) : hits.length === 0 ? (
        <NoOption looking={looking} typed={query} />
      ) : (
        <div data-slot="pick-groups">
          {hits.map((f) => (
            <div key={f.key} role="group" aria-label={f.label}>
              <p data-slot="pick-group" aria-hidden>
                {f.label}
              </p>
              <OptionList
                label={f.label}
                options={f.options}
                value={f.value}
                onChange={(v) => onChange(f.key, v)}
                single={f.single ?? false}
                {...(f.labels ? { labels: f.labels } : {})}
              />
            </div>
          ))}
        </div>
      )}
      {fields.some((f) => f.value.length > 0) ? (
        <div data-slot="pick-foot">
          <button type="button" data-slot="pick-link" onClick={onClear}>
            Clear all filters
          </button>
        </div>
      ) : null}
    </div>
  )
}

type OneProps = Omit<PanelProps, 'fields' | 'onClear'> & { field: FilterField; onBack: () => void }

const One = ({ field, onChange, onBack, looking = false, onAsk }: OneProps) => {
  const leave = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== 'Backspace' || !(e.target instanceof HTMLInputElement) || e.target.value !== '') return
    e.preventDefault()
    onBack()
  }
  return (
    <div onKeyDown={leave}>
      <button type="button" data-slot="pick-back" aria-label={`Back from ${field.label}`} onClick={onBack}>
        <Icon name="arrow-left" size={14} />
        {field.label}
      </button>
      <PickPanel
        label={field.label}
        options={field.options}
        value={field.value}
        onChange={(v) => onChange(field.key, v)}
        looking={looking}
        onAsk={onAsk}
        {...(field.total === undefined ? {} : { total: field.total })}
        single={field.single ?? false}
        {...(field.labels ? { labels: field.labels } : {})}
      />
    </div>
  )
}

const Panel = ({ fields, onClear, ...rest }: PanelProps) => {
  const [at, setAt] = useState<string | null>(null)
  const field = fields.find((f) => f.key === at)
  return field ? (
    <One key={field.key} field={field} onBack={() => setAt(null)} {...rest} />
  ) : (
    <First fields={fields} onClear={onClear} onOpen={setAt} {...rest} />
  )
}

export const Filters = ({ openOnMount, ...props }: FiltersProps & OpenOnMount) => (
  <Popover
    label="Filters"
    placement="end"
    {...filtersTrigger(props)}
    {...(openOnMount ? { openOnMount } : {})}
  >
    {() => (
      <Panel
        fields={props.fields}
        onChange={props.onChange}
        onClear={props.onClear}
        looking={props.looking ?? false}
        onAsk={props.onAsk}
      />
    )}
  </Popover>
)
