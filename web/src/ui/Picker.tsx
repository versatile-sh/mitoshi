import { useId, useState, type KeyboardEvent, type ReactNode } from 'react'
import { Icon, type IconName } from './Icon'
import { Popover, type PopoverPlacement } from './Popover'
import type { TooltipPlacement } from './Tooltip'

export type PickerOption = {
  value: string
  text: string
  label?: ReactNode
  group?: string
  icon?: IconName
  mark?: ReactNode
  hint?: string
}

export type PickerProps = {
  label: string
  trigger: ReactNode
  triggerClassName?: string
  title?: string
  tip?: string
  tipPlacement?: TooltipPlacement
  options: PickerOption[]
  value?: string
  onSelect: (value: string) => void
  searchable?: boolean
  placeholder?: string
  emptyText?: string
  placement?: PopoverPlacement
  caret?: boolean
}

const focusEl = (el: HTMLDivElement | null): void => el?.focus({ preventScroll: true })

type ListProps = Pick<
  PickerProps,
  'label' | 'options' | 'value' | 'onSelect' | 'searchable' | 'placeholder' | 'emptyText'
> & { close: () => void }

const List = ({ label, options, value, onSelect, searchable, placeholder, emptyText, close }: ListProps) => {
  const uid = useId()
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const q = query.trim().toLowerCase()
  const shown = options.filter((o) => !q || o.text.toLowerCase().includes(q))
  const current = shown[Math.min(active, shown.length - 1)]
  const choose = (o: PickerOption) => {
    onSelect(o.value)
    close()
  }
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const step = e.key === 'ArrowDown' ? 1 : -1
      setActive((i) => Math.max(0, Math.min(shown.length - 1, i + step)))
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault()
      setActive(e.key === 'Home' ? 0 : shown.length - 1)
    } else if (e.key === 'Enter' && current) {
      e.preventDefault()
      choose(current)
    }
  }
  return (
    <div className="picker" tabIndex={-1} onKeyDown={onKey} ref={searchable ? undefined : focusEl}>
      {searchable ? (
        <label className="picker-search">
          <Icon name="search" />
          <span className="visually-hidden">{label}</span>
          <input
            autoFocus
            type="text"
            role="combobox"
            aria-expanded
            aria-controls={`${uid}-list`}
            aria-activedescendant={current ? `${uid}-${current.value}` : undefined}
            autoComplete="off"
            spellCheck={false}
            placeholder={placeholder ?? 'Search'}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value)
              setActive(0)
            }}
          />
        </label>
      ) : null}
      <ul className="picker-list" role="listbox" id={`${uid}-list`} aria-label={label}>
        {shown.length === 0 ? (
          <li className="picker-empty" role="presentation">
            {emptyText ?? 'Nothing matches'}
          </li>
        ) : (
          shown.map((o, i) => (
            <li key={o.value} role="presentation">
              {o.group && o.group !== shown[i - 1]?.group ? <p className="picker-group">{o.group}</p> : null}
              <div
                id={`${uid}-${o.value}`}
                role="option"
                aria-selected={o.value === value}
                className={o.value === current?.value ? 'picker-option is-active' : 'picker-option'}
                onMouseDown={(e) => e.preventDefault()}
                onMouseMove={() => setActive(i)}
                onClick={() => choose(o)}
              >
                {o.mark ?? (o.icon ? <Icon name={o.icon} /> : null)}
                <span className="picker-text">{o.label ?? o.text}</span>
                {o.hint ? <span className="picker-hint mono">{o.hint}</span> : null}
                {o.value === value ? <Icon name="check" size={14} /> : null}
              </div>
            </li>
          ))
        )}
      </ul>
    </div>
  )
}

export const Picker = ({
  trigger,
  triggerClassName,
  title,
  tip,
  tipPlacement,
  placement,
  caret,
  ...list
}: PickerProps) => (
  <Popover
    label={list.label}
    trigger={trigger}
    {...(triggerClassName ? { triggerClassName } : {})}
    {...(title ? { title } : {})}
    {...(tip ? { tip } : {})}
    {...(tipPlacement ? { tipPlacement } : {})}
    {...(placement ? { placement } : {})}
    {...(caret === undefined ? {} : { caret })}
  >
    {(close) => <List {...list} close={close} />}
  </Popover>
)
