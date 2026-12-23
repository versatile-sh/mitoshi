import { useRef, useState, type ReactNode, type Ref } from 'react'
import { flushSync } from 'react-dom'
import { useCaughtUp } from '../../app/route'
import { useClipboard } from '../../lib/clipboard'
import { useMedia } from '../../lib/media'
import {
  Button,
  Filters,
  Icon,
  Menu,
  MenuItem,
  MultiSelect,
  Popover,
  SearchField,
  Segmented,
  Tip,
  type FilterField,
} from '../../ui'
import { saveCsv, type CsvList } from './csv'
import './opened.css'

/** The ways to read a list: `title` names the one on screen and `about` says what it shows. */
export type Switcher<V extends string> = {
  label: string
  value: V
  options: { value: V; label: string }[]
  onChange: (value: V) => void
  title: string
  about: string
}

type SearchProps = { label: string; q: string | undefined; onSearch: (q: string) => void }

const Search = ({ label, q = '', onSearch, inputRef }: SearchProps & { inputRef: Ref<HTMLInputElement> }) => {
  const caughtUp = useCaughtUp()
  const [text, setText] = useState(q)
  if (caughtUp && q !== text) setText(q)
  return (
    <SearchField
      label={label}
      placeholder="Search"
      inputRef={inputRef}
      value={text}
      onChange={(next) => {
        setText(next)
        onSearch(next)
      }}
    />
  )
}

/** Copies a text from a menu, which stays open to say that it did. */
export const CopyItem = ({
  text,
  disabled = false,
  children,
}: {
  text: () => string
  disabled?: boolean
  children: string
}) => {
  const [copied, copy] = useClipboard()
  return (
    <MenuItem icon={copied ? 'check' : 'copy'} disabled={disabled} onSelect={() => void copy(text())}>
      {copied ? 'Copied' : children}
    </MenuItem>
  )
}

/** Saves a list as CSV from a menu, with every row and not only the ones on screen. */
export const SaveItem = ({
  path,
  params,
  onDone,
  children,
}: Pick<CsvList, 'path' | 'params'> & { onDone: () => void; children: string }) => (
  <MenuItem
    icon="download"
    onSelect={() => {
      onDone()
      saveCsv({ path, params })
    }}
  >
    {children}
  </MenuItem>
)

/** What a list can be filtered by, before the address says which options are on. */
export type FilterChoice = Omit<FilterField, 'value'>

/** A filter with the options that are on; none lets everything pass. */
export const filterOf = (choice: FilterChoice, value: readonly string[] = []): FilterField => ({
  ...choice,
  value: [...value],
})

type SetFilter = (key: string, value: string[]) => void

const ROOM = '(min-width: 96rem)'

const isOn = (f: FilterField): boolean => f.value.length > 0

const STRIP_ROOM = '(min-width: 112rem)'
const CHIPS = 2

type NarrowProps = { filters: FilterField[]; onFilter: SetFilter; onClear: () => void; strip?: boolean }

/** The filters of a list: one button for all when they are many, and what is on as chips where there is room. In the `strip` of the tabs a narrow window has only the button, and it counts what is on when that needs more than two chips. */
export const Narrow = ({ filters, onFilter, onClear, strip = false }: NarrowProps) => {
  const roomy = useMedia(strip ? STRIP_ROOM : ROOM)
  const on = filters.filter(isOn)
  const folds = filters.length > (roomy ? CHIPS : strip ? 0 : 1)
  const chips = !folds ? filters : roomy && (!strip || on.length <= CHIPS) ? on : []
  return (
    <>
      {folds ? (
        <Filters fields={filters} counted={chips.length < on.length} onChange={onFilter} onClear={onClear} />
      ) : null}
      {chips.length > 0 ? (
        <span className="e2e-chips">
          {chips.map(({ key, ...f }) => (
            <MultiSelect key={key} {...f} onChange={(value) => onFilter(key, value)} />
          ))}
        </span>
      ) : null}
    </>
  )
}

export type ListBarProps<V extends string> = {
  switcher?: Switcher<V> | undefined
  search: SearchProps
  filters: FilterField[]
  onFilter: SetFilter
  left: string
  narrowed: boolean
  onClear: () => void
  more: string
  menu: (close: () => void) => ReactNode
}

/** The one row over a list: the ways to read it, the search and the filters with what they leave, and a menu named by `more` with the rest. A phone has the search behind a button. */
export const ListBar = <V extends string>({
  switcher,
  search,
  filters,
  onFilter,
  left,
  narrowed,
  onClear,
  more,
  menu,
}: ListBarProps<V>) => {
  const [finding, setFinding] = useState(Boolean(search.q))
  const field = useRef<HTMLInputElement>(null)
  return (
    <div
      className={finding ? 'e2e-filters e2e-bar is-finding' : 'e2e-filters e2e-bar'}
      role="group"
      aria-label="Filters"
    >
      {switcher ? (
        <span className="e2e-views">
          <Segmented<V>
            label={switcher.label}
            value={switcher.value}
            options={switcher.options}
            onChange={switcher.onChange}
          />
          <Tip tip={switcher.about} placement="below" align="start">
            <Icon name="info" size={14} label={`About ${switcher.title}`} />
          </Tip>
        </span>
      ) : null}
      <Search {...search} inputRef={field} />
      <span className="e2e-find">
        <Button
          variant="secondary"
          icon="search"
          aria-label={search.label}
          aria-expanded={finding}
          onClick={() => {
            flushSync(() => setFinding(!finding))
            field.current?.focus()
          }}
        />
      </span>
      {filters.length > 0 ? <Narrow filters={filters} onFilter={onFilter} onClear={onClear} /> : null}
      {narrowed ? (
        <span className="e2e-left">
          {left ? <span className="muted">{left}</span> : null}
          <Button variant="ghost" icon="x" onClick={onClear}>
            Clear
          </Button>
        </span>
      ) : null}
      <span className="e2e-bar-end">
        <Popover
          label={more}
          placement="end"
          caret={false}
          triggerClassName="is-quiet"
          trigger={<Icon name="more" size={16} />}
        >
          {(close) => <Menu label={more}>{menu(close)}</Menu>}
        </Popover>
      </span>
    </div>
  )
}
