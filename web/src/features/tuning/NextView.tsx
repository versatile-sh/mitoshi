import { useMemo, useState } from 'react'
import { go } from '../../app/navigate'
import type { PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { Treemap } from '../../lib/chart'
import { duration, pct, plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { Button, Cell, Segmented, Skeleton, Table, Td, Th, useFirstLoad } from '../../ui'
import { money } from '../cost/derive'
import { ClipText } from '../fleet/ClipText'
import { NothingInRange } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import {
  boxesOf,
  inScope,
  kindColor,
  kindName,
  kindsOf,
  nodeOf,
  shareText,
  stillReading,
  type TimeNode,
  type TuningReport,
} from './report'
import { SuggestionItem } from './SuggestionItem'
import { tuningCsv, type TuningRead } from './tuningApi'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

type Look = 'map' | 'table'

const looks: { value: Look; label: string }[] = [
  { value: 'map', label: 'Map' },
  { value: 'table', label: 'Table' },
]

const scopeHref = (route: TuningRoute, repo?: string, workflow?: string): string =>
  href({
    name: 'tuning',
    ...(route.tab ? { tab: route.tab } : {}),
    ...(repo ? { only: repo } : {}),
    ...(repo && workflow ? { workflow } : {}),
  })

const Kinds = ({ nodes, whole }: { nodes: TimeNode[]; whole: number }) => {
  const kinds = useMemo(() => {
    const all: TimeNode = {
      label: '',
      repo: '',
      kind: null,
      runnerS: whole,
      costMicros: 0,
      n: 0,
      medianS: 0,
      rest: false,
      children: nodes,
    }
    return kindsOf(all)
  }, [nodes, whole])
  return (
    <ul className="tn-kinds" aria-label="Runner time by kind of step">
      {kinds.map((k) => (
        <li key={k.kind}>
          <span className="tn-swatch" style={{ ['--c' as string]: kindColor(k.kind) }} />
          <span>{kindName[k.kind]}</span>
          <span className="mono">{shareText(k.pct)}</span>
        </li>
      ))}
    </ul>
  )
}

const TimeTable = ({ nodes, whole, open }: { nodes: TimeNode[]; whole: number; open: boolean }) => (
  <Table label="Runner time" className="tn-time pf-snug" density="tight" sticky stack>
    <thead>
      <tr>
        <th scope="col">{open ? 'Job' : 'Workflow'}</th>
        <Th num>Runner time</Th>
        <Th num>Share</Th>
        <Th
          num
          tip={open ? 'The median time of one machine of this job.' : 'The median runner time of one run.'}
        >
          Median
        </Th>
        <Th num>Cost</Th>
      </tr>
    </thead>
    <tbody>
      {nodes.map((n) => (
        <tr key={`${n.repo}/${n.label}`}>
          <Td className="col-main">
            <ClipText className="dt-name">{n.repo ? `${n.repo} · ${n.label}` : n.label}</ClipText>
          </Td>
          <Td className="col-num mono" label="Runner time">
            {duration(n.runnerS)}
          </Td>
          <Td className="col-num mono" label="Share">
            {pct(whole > 0 ? (100 * n.runnerS) / whole : 0, 1)}
          </Td>
          <Td className="col-num mono" label="Median">
            {n.medianS > 0 ? duration(n.medianS) : <span className="muted">n/a</span>}
          </Td>
          <Td className="col-num mono" label="Cost">
            {money(n.costMicros)}
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)

/** The least height of the window, in rem, in which the map and the list each keep their place and scroll inside it. */
const ROOM_ROWS = 34

/** The runner time as a map or as a table. */
export const TimePanel = ({
  data,
  first,
  route,
  lines,
  size,
}: {
  data: TuningReport | undefined
  first: boolean
  route: TuningRoute
  lines: string[]
  size: 'fill' | 'grow'
}) => {
  const [look, setLook] = useState<Look>('map')
  const view = useMemo(() => {
    if (!data) return null
    const rows = data.map.workflows.filter((w) => !route.only || w.repo === route.only)
    const open = nodeOf(rows, { repo: route.only, workflow: route.workflow })
    const nodes = open ? open.children : rows
    return {
      open,
      rows,
      nodes,
      whole: nodes.reduce((sum, n) => sum + n.runnerS, 0),
      boxes: boxesOf(rows, open),
    }
  }, [data, route.only, route.workflow])
  const pick = (id: string): void => {
    const row = view?.open ? undefined : view?.rows[Number(id.split('/')[0])]
    if (row && !row.rest) go(scopeHref(route, row.repo, row.label))
  }
  const title = view?.open ? `Where the time of ${view.open.label} goes` : 'Where the time goes'
  return (
    <Cell
      id="tuning-time"
      title={title}
      size={size}
      info="The runner time of the range: each box is as large as its share. Workflows are cut by kind of step; open one to see its jobs and their steps."
      data={view?.nodes}
      actions={
        <>
          {view?.open ? (
            <Button variant="ghost" onClick={() => go(scopeHref(route, route.only))}>
              All workflows
            </Button>
          ) : null}
          <Segmented label="Show the time as" value={look} options={looks} onChange={setLook} />
        </>
      }
    >
      {first || !view ? (
        <Skeleton lines={8} />
      ) : view.nodes.length === 0 ? (
        <NothingInRange
          title={route.workflow ? 'This workflow is too small to show' : 'No job in this range'}
          why={
            route.workflow
              ? 'Its time is part of “Everything else”. Choose its repository alone to see it.'
              : 'The time is counted from the jobs of the runs in the selected time range.'
          }
        />
      ) : look === 'table' ? (
        <div className="pf-slot">
          <TimeTable nodes={view.nodes} whole={view.whole} open={view.open !== null} />
          <Evidence lines={lines} />
        </div>
      ) : (
        <div className="tn-map">
          <Treemap
            label={
              view.open
                ? `Runner time of ${view.open.label} by job and step`
                : 'Runner time by workflow and kind of step'
            }
            kind="seconds"
            nodes={view.boxes}
            {...(view.open ? {} : { onPick: pick })}
          />
          <Kinds nodes={view.nodes} whole={view.whole} />
          <Evidence lines={lines} />
        </div>
      )}
    </Cell>
  )
}

/** The changes worth making, the one that saves the most first. */
export const Suggestions = ({
  tuning,
  first,
  route,
  size,
}: {
  tuning: TuningRead
  first: boolean
  route: TuningRoute
  size: 'fill' | 'grow'
}) => {
  const { data, arg } = tuning
  const [open, setOpen] = useState<string | null>(null)
  const rows = useMemo(
    () => (data?.suggestions ?? []).filter(inScope({ repo: route.only, workflow: route.workflow })),
    [data, route.only, route.workflow],
  )
  return (
    <Cell
      id="tuning-next"
      title="What to change next"
      size={size}
      meta={first ? undefined : plural(rows.length, 'change')}
      info="Changes to the workflow files, those that save the most waiting in 30 days first. Each one is measured against today, so two of them together can save less than their sum. Nothing is changed for you."
      data={rows}
      actions={<CsvLink to={tuningCsv(arg)} part={Boolean(route.only)} />}
    >
      {first || !data || (rows.length === 0 && stillReading(data) > 0) ? (
        <Skeleton lines={8} />
      ) : rows.length === 0 ? (
        <NothingInRange
          title="No change is worth making here"
          why="A change is listed when it saves at least 10 seconds and 5% of a run, or 5% of its cost, and enough runs back the estimate."
        />
      ) : (
        <ol className="tn-list">
          {rows.map((s) => (
            <SuggestionItem
              key={s.id}
              s={s}
              open={open === s.id}
              onToggle={() => setOpen(open === s.id ? null : s.id)}
            />
          ))}
        </ol>
      )}
    </Cell>
  )
}

/** Where the runner time goes beside the changes worth making, both narrowed by the same choice of workflow. */
export const NextView = ({
  route,
  tuning,
  lines,
}: {
  route: TuningRoute
  tuning: TuningRead
  lines: string[]
}) => {
  const { data, isLoading } = tuning
  const first = useFirstLoad(isLoading, data !== undefined)
  const room = useRoomForLists(ROOM_ROWS)
  const size = room ? 'fill' : 'grow'
  return (
    <div className="fill-host">
      <div className={`panel-frame tn-frame${room ? '' : ' is-whole'}`}>
        <TimePanel data={data} first={first} route={route} lines={lines} size={size} />
        <Suggestions tuning={tuning} first={first} route={route} size={size} />
      </div>
    </div>
  )
}
