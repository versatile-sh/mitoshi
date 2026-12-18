import { useId, useState } from 'react'
import { Icon } from './Icon'
import { Popover } from './Popover'

export type MultiSelectProps = {
  label: string
  options: string[]
  value: string[]
  onChange: (value: string[]) => void
  allLabel?: string
}

type PanelProps = Pick<MultiSelectProps, 'label' | 'options' | 'value' | 'onChange'>

const Panel = ({ label, options, value, onChange }: PanelProps) => {
  const uid = useId()
  const [query, setQuery] = useState('')
  const q = query.trim().toLowerCase()
  const shown = options.filter((o) => !q || o.toLowerCase().includes(q))
  const toggle = (o: string) => onChange(value.includes(o) ? value.filter((v) => v !== o) : [...value, o])
  return (
    <div className="picker">
      <label className="picker-search">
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
        />
      </label>
      <div className="picker-actions">
        <button type="button" className="picker-link" onClick={() => onChange(shown)}>
          Select shown
        </button>
        <button
          type="button"
          className="picker-link"
          onClick={() => onChange([])}
          disabled={value.length === 0}
        >
          Clear
        </button>
      </div>
      <ul className="picker-list" aria-label={label}>
        {shown.length === 0 ? (
          <li className="picker-empty">Nothing matches</li>
        ) : (
          shown.map((o) => (
            <li key={o}>
              <label className="picker-check" htmlFor={`${uid}-${o}`}>
                <input
                  id={`${uid}-${o}`}
                  type="checkbox"
                  checked={value.includes(o)}
                  onChange={() => toggle(o)}
                />
                <span className="picker-text" title={o}>
                  {o}
                </span>
              </label>
            </li>
          ))
        )}
      </ul>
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
