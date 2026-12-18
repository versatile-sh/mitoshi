import { useState, type FocusEvent, type KeyboardEvent, type ReactNode } from 'react'
import { replaceSearch, useSearch } from '../app/urlState'
import { Button } from './Button'
import { Dialog } from './Dialog'
import { Icon, type IconName } from './Icon'
import { Segmented } from './Segmented'

export type PanelMenuProps = { id: string; title: string; data?: unknown; children: ReactNode }

type Flat = Record<string, string>

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

const cellText = (v: unknown): string => {
  if (v === null || v === undefined) return ''
  if (typeof v === 'object') return JSON.stringify(v)
  if (typeof v === 'string') return v
  if (typeof v === 'number' || typeof v === 'boolean' || typeof v === 'bigint') return `${v}`
  return ''
}

const flatten = (data: unknown): Flat[] | null => {
  if (!Array.isArray(data) || data.length === 0 || !data.every(isRecord)) return null
  return data.map((row) => Object.fromEntries(Object.entries(row).map(([k, v]) => [k, cellText(v)])))
}

const InspectTable = ({ rows }: { rows: Flat[] }) => {
  const columns = [...new Set(rows.flatMap((r) => Object.keys(r)))]
  return (
    <div className="inspect-wrap">
      <table className="inspect-table">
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
      </table>
    </div>
  )
}

type InspectView = 'data' | 'json'

const shareUrl = (id: string): string => {
  const q = new URLSearchParams(location.search)
  q.set('viewPanel', id)
  return `${location.origin}${location.pathname}?${q.toString()}${location.hash}`
}

const closeView = (): void => replaceSearch((q) => q.delete('viewPanel'))

const Item = ({ icon, onClick, children }: { icon: IconName; onClick: () => void; children: ReactNode }) => (
  <button type="button" role="menuitem" className="menu-item" onClick={onClick}>
    <Icon name={icon} />
    <span>{children}</span>
  </button>
)

export const PanelMenu = ({ id, title, data, children }: PanelMenuProps) => {
  const viewing = new URLSearchParams(useSearch()).get('viewPanel') === id
  const [open, setOpen] = useState(false)
  const [inspect, setInspect] = useState(false)
  const [view, setView] = useState<InspectView>('data')
  const [note, setNote] = useState('')
  const rows = flatten(data)
  const hasData = data !== undefined

  const flash = (text: string) => {
    setNote(text)
    setTimeout(() => setNote(''), 1600)
    setOpen(false)
  }
  const copy = (text: string, done: string) => {
    void navigator.clipboard.writeText(text).then(
      () => flash(done),
      () => flash('Copy failed'),
    )
  }
  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false)
  }
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Escape') setOpen(false)
  }

  return (
    <div className="cell-menu" onBlur={onBlur} onKeyDown={onKey}>
      <Button
        variant="ghost"
        icon={note ? 'check' : 'more'}
        aria-label={`Menu of ${title}`}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      />
      {note ? (
        <span className="visually-hidden" role="status">
          {note}
        </span>
      ) : null}
      {open ? (
        <div className="cell-menu-pop" role="menu" aria-label={`Actions of ${title}`}>
          <Item
            icon="expand"
            onClick={() => {
              setOpen(false)
              replaceSearch((q) => q.set('viewPanel', id))
            }}
          >
            View
          </Item>
          {hasData ? (
            <Item
              icon="code"
              onClick={() => {
                setOpen(false)
                setInspect(true)
              }}
            >
              Inspect
            </Item>
          ) : null}
          {hasData ? (
            <Item
              icon="copy"
              onClick={() =>
                copy(
                  JSON.stringify({ panel: title, id, at: new Date().toISOString(), data }, null, 2),
                  'Copied for AI',
                )
              }
            >
              Copy for AI
            </Item>
          ) : null}
          <Item icon="link" onClick={() => copy(shareUrl(id), 'Link copied')}>
            Share link
          </Item>
        </div>
      ) : null}
      <Dialog open={viewing} onClose={closeView} title={title} size="lg">
        {viewing ? children : null}
      </Dialog>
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
