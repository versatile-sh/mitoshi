import { useState, type ReactNode } from 'react'
import { Menu, MenuContent, MenuItem, MenuTrigger } from '@ui-sdk/react/menu'
import { replaceSearch, useSearch } from '../../app/urlState'
import { copyText } from '../../lib/clipboard'
import { dateTime } from '../../lib/format'
import { isRecord } from '../../lib/record'
import { Icon, type IconName } from '../Icon'
import { Table } from '../Table'
import type { OpenOnMount } from '../lazy'
import type { PanelAction, PanelMenuProps } from '../PanelMenu'
import { usePanelPlace } from '../PanelPlace'
import { Segmented } from '../Segmented'
import { SaveItems, TableItem, useChartTools, useNote } from './chartTools'
import { Dialog } from './Dialog'
import { actOnPlace, PlaceItems } from './PlaceItems'
import './sdk.css'

export type { PanelMenuProps }

type Flat = Record<string, string>
type InspectView = 'data' | 'json'

const MOMENTS = { from: 1e12, to: 1e13 }

const numberText = (v: number): string =>
  Number.isInteger(v)
    ? v > MOMENTS.from && v < MOMENTS.to
      ? dateTime(v)
      : `${v}`
    : `${Number(v.toFixed(3))}`

const cellText = (v: unknown): string => {
  if (v === null || v === undefined) return ''
  if (typeof v === 'object') return JSON.stringify(v)
  if (typeof v === 'string') return v
  if (typeof v === 'number') return numberText(v)
  if (typeof v === 'boolean' || typeof v === 'bigint') return `${v}`
  return ''
}

const flatten = (data: unknown): Flat[] | null => {
  if (!Array.isArray(data) || data.length === 0 || !data.every(isRecord)) return null
  return data.map((row) => Object.fromEntries(Object.entries(row).map(([k, v]) => [k, cellText(v)])))
}

const InspectTable = ({ rows }: { rows: Flat[] }) => {
  const columns = [...new Set(rows.flatMap((r) => Object.keys(r)))]
  return (
    <Table bleed={false} density="tight">
      <thead>
        <tr>
          {columns.map((c) => (
            <th key={c} scope="col">
              {c}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((r, i) => (
          <tr key={i}>
            {columns.map((c) => (
              <td key={c} className="mono">
                {r[c] ?? ''}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const shareUrl = (id: string): string => {
  const q = new URLSearchParams(location.search)
  q.set('viewPanel', id)
  return `${location.origin}${location.pathname}?${q.toString()}${location.hash}`
}

const closeView = (): void => replaceSearch((q) => q.delete('viewPanel'))

type ItemProps = { value: string; icon: IconName; disabled?: boolean; children: ReactNode }

const Item = ({ value, icon, disabled = false, children }: ItemProps) => (
  <MenuItem value={value} disabled={disabled}>
    <Icon name={icon} />
    <span>{children}</span>
  </MenuItem>
)

const NO_ACTIONS: readonly PanelAction[] = []

export const PanelMenu = ({
  id,
  title,
  target,
  data,
  more = NO_ACTIONS,
  openOnMount = false,
  children,
}: PanelMenuProps & OpenOnMount) => {
  const viewing = new URLSearchParams(useSearch()).get('viewPanel') === id
  const place = usePanelPlace()
  const [inspect, setInspect] = useState(false)
  const [view, setView] = useState<InspectView>('data')
  const [note, say] = useNote()
  const charts = useChartTools(title, target, say)
  const rows = flatten(data)
  const hasData = data !== undefined

  const copy = (text: string, done: string) => {
    void copyText(text).then((ok) => say(ok ? done : 'Copy failed'))
  }
  const act = (value: string) => {
    if (actOnPlace(place, value)) return
    if (value === 'view') replaceSearch((q) => q.set('viewPanel', id))
    else if (value === 'inspect') setInspect(true)
    else if (value === 'ai')
      copy(JSON.stringify({ panel: title, id, at: new Date().toISOString(), data }, null, 2), 'Copied for AI')
    else if (value === 'link') copy(shareUrl(id), 'Link copied')
    else {
      const own = more.find((a) => a.label === value)
      if (own?.copy) copy(own.copy(), 'Copied')
      else if (own) own.run?.()
      else charts.act(value)
    }
  }

  return (
    <div className="panel-menu">
      <Menu onAction={act} defaultOpen={openOnMount}>
        <MenuTrigger className="btn btn-ghost btn-icon" aria-label={`Menu of ${title}`}>
          <Icon name={note ? 'check' : 'more'} />
        </MenuTrigger>
        <MenuContent aria-label={`Actions of ${title}`} align="end">
          <PlaceItems place={place} />
          {more.map((a) => (
            <Item key={a.label} value={a.label} icon={a.icon} disabled={a.disabled ?? false}>
              {a.label}
            </Item>
          ))}
          {place ? null : (
            <Item value="view" icon="expand">
              View
            </Item>
          )}
          <TableItem panel={target} />
          {hasData ? (
            <Item value="inspect" icon="code">
              Inspect
            </Item>
          ) : null}
          {hasData ? (
            <Item value="ai" icon="copy">
              Copy for AI
            </Item>
          ) : null}
          {place ? null : (
            <Item value="link" icon="link">
              Share link
            </Item>
          )}
          <SaveItems panel={target} />
        </MenuContent>
      </Menu>
      {note ? (
        <span className="visually-hidden" role="status">
          {note}
        </span>
      ) : null}
      <Dialog open={viewing} onClose={closeView} title={title} size="lg">
        {viewing ? children : null}
      </Dialog>
      {charts.table}
      <Dialog open={inspect} onClose={() => setInspect(false)} title={`Inspect: ${title}`} size="lg">
        {inspect ? (
          <>
            <div className="inspect-bar">
              <Segmented
                label="Inspect view"
                value={rows ? view : 'json'}
                options={
                  rows
                    ? [
                        { value: 'data', label: 'Data' },
                        { value: 'json', label: 'JSON' },
                      ]
                    : [{ value: 'json', label: 'JSON' }]
                }
                onChange={setView}
              />
            </div>
            {rows && view === 'data' ? (
              <InspectTable rows={rows} />
            ) : (
              <pre className="inspect-json mono">{JSON.stringify(data, null, 2)}</pre>
            )}
          </>
        ) : null}
      </Dialog>
    </div>
  )
}
