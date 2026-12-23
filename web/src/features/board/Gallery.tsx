import {
  memo,
  startTransition,
  useDeferredValue,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { boardParts } from '../../app/pages'
import { MAX_PANES, panesOf, type Node } from '../../lib/board'
import { afterPause, createTurns, idleWithin } from '../../lib/turns'
import {
  Button,
  Dialog,
  DialogActions,
  Empty,
  Icon,
  PanelPlaceProvider,
  SearchField,
  Tabs,
  tabIds,
  type PanelPlace,
} from '../../ui'
import type { GroupId } from './catalog'
import { matching, onlyOf, panelsOf, useGroups, type Listed } from './known'
import { PanelBody } from './PanelBody'
import { Waiting } from './panels/parts'
import { replaceDraft } from './session'
import { added } from './steps'
import './gallery.css'

const BASE = 'board-gallery'
const PASSED_BY_MS = 250
const LATEST_MS = 400
const A_ROW = 4

const add = ({ id, title }: Listed): void =>
  replaceDraft(
    (root) => added(root, { panel: id, size: 1 }),
    () => `${title} added`,
  )

const soon = idleWithin(LATEST_MS)
const inTurn = createTurns({ soon, first: afterPause(PASSED_BY_MS, soon), atOnce: A_ROW })

const useTurn = (): boolean => {
  const [hasTurn, setTurn] = useState(false)
  useEffect(
    function waitForTheTurn() {
      return hasTurn ? undefined : inTurn(() => startTransition(() => setTurn(true)))
    },
    [hasTurn],
  )
  return hasTurn
}

const Preview = ({ panel: { id, shape } }: { panel: Listed }) => {
  const isDrawn = useTurn()
  const place = useMemo<PanelPlace>(
    () => ({ id: `gallery-${id}`, only: onlyOf(id), bare: true, actions: [] }),
    [id],
  )
  return (
    <div className="board gallery-view" data-shape={shape} inert>
      <div className="board-pane">
        <div className="board-content">
          <PanelPlaceProvider value={place}>
            {isDrawn ? <PanelBody panel={id} repo={undefined} /> : <Waiting panel={id} />}
          </PanelPlaceProvider>
        </div>
      </div>
    </div>
  )
}

type CardProps = { panel: Listed; times: number; isFull: boolean }

const Card = memo(function Card({ panel, times, isFull }: CardProps) {
  const { id, title, asks } = panel
  return (
    <li className="gallery-card">
      <Preview panel={panel} />
      <button
        type="button"
        className="gallery-add"
        aria-label={`Add ${title}${times > 0 ? ', on the dashboard already' : ''}`}
        aria-describedby={`gallery-asks-${id}`}
        aria-disabled={isFull}
        onClick={() => {
          if (!isFull) add(panel)
        }}
      >
        <span className="gallery-name">{title}</span>
        <span className="gallery-mark">
          {times > 1 ? times : null}
          <Icon name={times > 0 ? 'check' : 'plus'} />
        </span>
      </button>
      <p id={`gallery-asks-${id}`} className="gallery-asks">
        {asks}
      </p>
    </li>
  )
})

/** Brings the code of the panels in one go, before their turn to be drawn comes. */
const bringCodeOf = (panels: readonly Listed[]): void => {
  const sources = new Set(panels.map((p) => p.from))
  void Promise.allSettled([...sources].map((from) => boardParts[from].warm()))
}

const timesOf = (root: Node | null): ReadonlyMap<string, number> => {
  const times = new Map<string, number>()
  for (const { panel } of panesOf(root)) times.set(panel, (times.get(panel) ?? 0) + 1)
  return times
}

type ShownProps = { root: Node | null; said: string; onClose: () => void }

const Shown = ({ root, said, onClose }: ShownProps) => {
  const [query, setQuery] = useState('')
  const [group, setGroup] = useState<GroupId>('results')
  const asked = useDeferredValue(query.trim())
  const seen = useDeferredValue(group)
  const panels = useMemo(() => (asked ? matching(asked) : panelsOf(seen)), [asked, seen])
  useEffect(
    function bringTheirCode() {
      bringCodeOf(panels)
    },
    [panels],
  )
  const list = useRef<HTMLDivElement>(null)
  useLayoutEffect(
    function startAtTheTop() {
      list.current?.scrollTo({ top: 0 })
    },
    [panels],
  )
  const times = useMemo(() => timesOf(root), [root])
  const count = panesOf(root).length
  const isFull = count >= MAX_PANES
  const groups = useGroups()
  const ids = tabIds(BASE, group)
  return (
    <div className="gallery">
      <div className="gallery-head">
        <SearchField
          label="Search the panels"
          placeholder="Search: cost, slow, pull requests"
          value={query}
          onChange={setQuery}
        />
        {query.trim() ? (
          <p className="gallery-found">
            {panels.length === 1 ? '1 panel fits' : `${panels.length} panels fit`}
          </p>
        ) : (
          <Tabs label="Kinds of panels" base={BASE} value={group} tabs={groups} onChange={setGroup} />
        )}
      </div>
      <div
        ref={list}
        className="gallery-list"
        {...(query.trim() ? {} : { role: 'tabpanel', id: ids.panel, 'aria-labelledby': ids.tab })}
      >
        {panels.length > 0 ? (
          <ul className="gallery-grid" aria-label={query.trim() ? 'Panels that fit' : undefined}>
            {panels.map((p) => (
              <Card key={p.id} panel={p} times={times.get(p.id) ?? 0} isFull={isFull} />
            ))}
          </ul>
        ) : (
          <Empty title={`No panel for “${asked}”`}>
            Try the name of a page, such as cost or delivery, or what you want to know.
          </Empty>
        )}
      </div>
      <DialogActions
        aside={
          <span className="gallery-count">
            {isFull ? `${count} panels, a dashboard holds no more` : `${count} of ${MAX_PANES} panels`}
            <span className="visually-hidden" role="status">
              {said}
            </span>
          </span>
        }
      >
        <Button variant="primary" onClick={onClose}>
          Done
        </Button>
      </DialogActions>
    </div>
  )
}

/** Every panel a dashboard can hold, drawn small with what it shows now; a click puts it on the dashboard. */
export const Gallery = ({ open, ...rest }: ShownProps & { open: boolean }) => (
  <Dialog open={open} onClose={rest.onClose} title="Add a panel" size="lg">
    {open ? <Shown {...rest} /> : null}
  </Dialog>
)
