import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { Listbox, ListboxItem, ListboxItemIndicator } from '@ui-sdk/react/listbox'
import { count } from '../../lib/format'
import { Icon } from '../Icon'
import type { OpenOnMount } from '../lazy'
import { multiSelectTrigger, optionText, type MultiSelectProps } from '../MultiSelect'
import { cutOptions, type Asked } from '../pick'
import { Popover } from './Popover'
import './sdk.css'

export type { MultiSelectProps }

type ListProps = Pick<MultiSelectProps, 'label' | 'options' | 'value' | 'onChange' | 'labels' | 'single'>

type PanelProps = Asked & ListProps

const ANY = ''
const FEW = 8
const ITEM = '[data-slot="listbox-item"][tabindex="0"], [data-slot="listbox-item"]'

const strings = (next: unknown): string[] =>
  Array.isArray(next) ? next.filter((v): v is string => typeof v === 'string') : []

/** The options of one filter with a check on the ones that are on; pressing the one of a `single` filter again takes it off. */
export const OptionList = ({ label, options, value, onChange, labels, single = false }: ListProps) => {
  const items = options.map((o) => (
    <ListboxItem key={o} value={o} label={optionText(o, labels)}>
      <span data-slot="pick-text" title={optionText(o, labels)}>
        {optionText(o, labels)}
      </span>
      <ListboxItemIndicator>
        <Icon name="check" size={14} />
      </ListboxItemIndicator>
    </ListboxItem>
  ))
  return single ? (
    <Listbox
      deselectable
      activation="manual"
      aria-label={label}
      value={value[0] ?? null}
      onValueChange={(next: string | null) => onChange(next === null ? [] : [next])}
    >
      {items}
    </Listbox>
  ) : (
    <Listbox multiple aria-label={label} value={value} onValueChange={(next) => onChange(strings(next))}>
      {items}
    </Listbox>
  )
}

/** Tells who has the options what the reader of an open filter looks for. */
export const useAsking = (onAsk: Asked['onAsk'], typed: string): void => {
  useEffect(
    function tellWhatIsLookedFor() {
      onAsk?.(typed)
    },
    [onAsk, typed],
  )
  useEffect(
    function tellThatItClosed() {
      return () => onAsk?.(null)
    },
    [onAsk],
  )
}

/** What stands in place of options: that none matches, that there are none, or that the others are still being looked through. */
export const NoOption = ({ looking, typed }: { looking: boolean; typed: string }) => (
  <p data-slot="pick-empty">
    {looking ? 'Looking…' : typed ? 'Nothing matches' : 'Nothing to choose from yet'}
  </p>
)

/** What a filter chip opens: its options, the first hundred of a long list, under a box to search them and two shortcuts once there are more than a glance takes in; a `single` filter has the choice `Any` in place of the shortcuts. */
export const PickPanel = (props: PanelProps) => {
  const { label, options, value, onChange, labels, single = false } = props
  const { total = options.length, looking = false, onAsk } = props
  const [query, setQuery] = useState('')
  const [on] = useState(value)
  const host = useRef<HTMLDivElement>(null)
  useAsking(onAsk, query)
  const few = onAsk === undefined && Math.max(total, options.length) <= FEW
  const q = few ? '' : query.trim().toLowerCase()
  const { shown, more } = useMemo(
    () =>
      cutOptions(q ? options.filter((o) => optionText(o, labels).toLowerCase().includes(q)) : options, on),
    [options, labels, q, on],
  )
  const left = more + Math.max(0, total - options.length)
  const open = single && !q
  const enterList = () => host.current?.querySelector<HTMLElement>(ITEM)?.focus()
  const toList = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key !== 'ArrowDown') return
    e.preventDefault()
    enterList()
  }
  useEffect(
    function focusTheListWithoutABox() {
      if (few) enterList()
    },
    [few],
  )
  return (
    <div data-slot="pick" ref={host}>
      {few ? null : (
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
      )}
      {single || few ? null : (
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
      )}
      {shown.length === 0 ? (
        <NoOption looking={looking} typed={q} />
      ) : (
        <OptionList
          label={label}
          options={open ? [ANY, ...shown] : shown}
          value={open && value.length === 0 ? [ANY] : value}
          onChange={(next) => onChange(next.filter((v) => v !== ANY))}
          single={single}
          labels={{ ...labels, [ANY]: 'Any' }}
        />
      )}
      {left > 0 && shown.length > 0 ? (
        <p data-slot="pick-more">{looking ? 'Looking…' : `${count(left)} more, type to find one`}</p>
      ) : null}
      {few && !single && value.length > 0 ? (
        <div data-slot="pick-foot">
          <button type="button" data-slot="pick-link" onClick={() => onChange([])}>
            Clear
          </button>
        </div>
      ) : null}
    </div>
  )
}

const askedOf = ({ total, looking = false, onAsk }: Asked): Asked => ({
  ...(total === undefined ? {} : { total }),
  looking,
  onAsk,
})

/** The chip of one filter with its options; a choice closes the list of a `single` one, which has no second. */
export const MultiSelect = ({ openOnMount, ...props }: MultiSelectProps & OpenOnMount) => (
  <Popover label={props.label} {...multiSelectTrigger(props)} {...(openOnMount ? { openOnMount } : {})}>
    {(close) => (
      <PickPanel
        label={props.label}
        options={props.options}
        value={props.value}
        onChange={(value) => {
          props.onChange(value)
          if (props.single) close()
        }}
        single={props.single ?? false}
        {...(props.labels ? { labels: props.labels } : {})}
        {...askedOf(props)}
      />
    )}
  </Popover>
)
