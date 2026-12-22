import { useState, type ReactNode } from 'react'
import { useAddressShown } from '../../app/route'
import { useClipboard } from '../../lib/clipboard'
import { Button, Icon, Menu, MenuItem, MultiSelect, Popover, SearchField, Segmented, Tip } from '../../ui'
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

/** One filter of a list; an absent value lets everything pass. */
export type ListFilter = {
  name: string
  options: readonly string[]
  labels?: Readonly<Record<string, string>> | undefined
  value: readonly string[] | undefined
  onChange: (value: string[]) => void
}

type SearchProps = { label: string; q: string | undefined; onSearch: (q: string) => void }

const Search = ({ label, q = '', onSearch }: SearchProps) => {
  const shown = useAddressShown()
  const [text, setText] = useState(q)
  if (shown && q !== text) setText(q)
  return (
    <SearchField
      label={label}
      placeholder="Search"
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

export type ListBarProps<V extends string> = {
  switcher?: Switcher<V> | undefined
  search: SearchProps
  filters: readonly ListFilter[]
  left: string
  onClear: (() => void) | null
  more: string
  menu: (close: () => void) => ReactNode
}

/** The one row over a list: the ways to read it, the search and the filters with what they leave, and a menu named by `more` with the rest. */
export const ListBar = <V extends string>({
  switcher,
  search,
  filters,
  left,
  onClear,
  more,
  menu,
}: ListBarProps<V>) => {
  const [unfolded, setUnfolded] = useState(false)
  const chosen = filters.filter((f) => f.value?.length).length
  return (
    <div
      className={unfolded ? 'e2e-filters e2e-bar is-open' : 'e2e-filters e2e-bar'}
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
      <Search {...search} />
      {filters.length > 0 ? (
        <>
          <span className="e2e-fold">
            <Button
              variant="secondary"
              icon="filter"
              aria-expanded={unfolded}
              onClick={() => setUnfolded(!unfolded)}
            >
              Filters{chosen > 0 ? <span className="mono muted"> {chosen}</span> : null}
            </Button>
          </span>
          <span className="e2e-chips">
            {filters.map((f) => (
              <MultiSelect
                key={f.name}
                label={f.name}
                options={[...f.options]}
                {...(f.labels ? { labels: f.labels } : {})}
                value={[...(f.value ?? [])]}
                onChange={f.onChange}
              />
            ))}
          </span>
        </>
      ) : null}
      {onClear ? (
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
