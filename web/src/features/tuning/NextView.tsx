import { useMemo, useState } from 'react'
import { go } from '../../app/navigate'
import type { PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { setVariable } from '../../app/variables'
import { Treemap } from '../../lib/chart'
import { duration, microUsd, plural, sharePct } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import {
  Button,
  Cell,
  ClipLink,
  RepoName,
  RouteLink,
  Segmented,
  Skeleton,
  Table,
  Td,
  Th,
  useFirstLoad,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { ROOM_ROWS } from '../fleet/room'
import { NothingInRange } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { Missing } from '../performance/Missing'
import { NothingFound } from '../performance/NothingFound'
import { readsLine, seenJobs } from '../performance/reads'
import { isWithoutFile, NoFile } from './NoFile'
import {
  boxesOf,
  inScope,
  kindColor,
  kindName,
  kindsOf,
  nodeOf,
  nodesIn,
  shareText,
  stillReading,
  type TimeNode,
  type TuningReport,
} from './report'
import { FigureHead, SuggestionItem } from './SuggestionItem'
import { tuningCsv, type TuningRead } from './tuningApi'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

type Look = 'map' | 'table'

const looks: { value: Look; label: string }[] = [
  { value: 'map', label: 'Map' },
  { value: 'table', label: 'Table' },
]

const flowHref = (n: TimeNode): string => href({ name: 'tuning', only: n.repo, workflow: n.label })

const Kinds = ({ nodes }: { nodes: readonly TimeNode[] }) => {
  const kinds = useMemo(() => kindsOf(nodes), [nodes])
  return (
    <ul className="tn-kinds" aria-label="Machine time by kind of step">
      {kinds.map((k) => (
        <li key={k.kind}>
          <span className="tn-swatch" style={{ ['--c' as string]: kindColor(k.kind) }} />
          <span>{k.kind === 'other' ? 'Other kinds' : kindName[k.kind]}</span>
          <span className="mono">{shareText(k.pct)}</span>
        </li>
      ))}
    </ul>
  )
}

type TimeTableProps = { nodes: readonly TimeNode[]; whole: number; open: boolean }

const TimeTable = ({ nodes, whole, open }: TimeTableProps) => (
  <Table label="Machine time" className="tn-time pf-snug" density="tight" sticky stack="lines">
    <thead>
      <tr>
        <th scope="col">{open ? 'Job' : 'Workflow'}</th>
        <Th num tip="The time of all runners added up.">
          Machine time
        </Th>
        <Th num>Share</Th>
        <Th
          num
          tip={
            open
              ? 'Half of the machines of this job took this long or less.'
              : 'Half of the runs took this much machine time or less.'
          }
        >
          Usual
        </Th>
        <Th num>Cost</Th>
      </tr>
    </thead>
    <tbody>
      {nodes.map((n) => (
        <tr key={`${n.repo}/${n.label}`}>
          <Td className="col-main">
            {n.repo && !n.rest ? (
              <ClipLink className="dt-name row-link" to={flowHref(n)} tip={`${n.repo} · ${n.label}`}>
                <RepoName repo={n.repo} /> · {n.label}
              </ClipLink>
            ) : (
              <ClipText className="dt-name">{n.label}</ClipText>
            )}
          </Td>
          <Td className="col-num col-lead mono" label="Machine time">
            {duration(n.runnerS)}
          </Td>
          <Td className="col-num mono" label="Share" unit="of all">
            {sharePct(whole > 0 ? (100 * n.runnerS) / whole : 0)}
          </Td>
          <Td
            className={n.medianS > 0 ? 'col-num mono' : 'col-num mono is-none'}
            label="Usual"
            unit="usually"
          >
            {n.medianS > 0 ? duration(n.medianS) : <Missing />}
          </Td>
          <Td className="col-num mono" label="Cost">
            {microUsd(n.costMicros)}
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)

type PanelSize = 'fill' | 'grow'

type TimePanelProps = {
  data: TuningReport | undefined
  first: boolean
  route: TuningRoute
  lines: string[]
  size: PanelSize
}

/** The machine time as a map or as a table. */
export const TimePanel = ({ data, first, route, lines, size }: TimePanelProps) => {
  const [look, setLook] = useState<Look>('map')
  const view = useMemo(() => {
    if (!data) return null
    const scope = { repo: route.only, workflow: route.workflow }
    const rows = nodesIn(data.map.workflows, scope)
    const open = nodeOf(rows, scope)
    const nodes = open ? open.children : rows
    return {
      open,
      rows,
      nodes,
      flows: open ? [open] : rows,
      whole: nodes.reduce((sum, n) => sum + n.runnerS, 0),
      boxes: boxesOf(rows, open),
    }
  }, [data, route.only, route.workflow])
  const pick = (id: string): void => {
    const row = view?.open ? undefined : view?.rows[Number(id.split('/')[0])]
    if (row && !row.rest) go(flowHref(row))
  }
  return (
    <Cell
      id="tuning-time"
      title={view?.open ? `Where the time of ${view.open.label} goes` : 'Where the time goes'}
      size={size}
      info="The machine time of the range: the time of all runners added up. Each box is as large as its share. Workflows are cut by kind of step, and a large step of no known kind stands under its own name; choose a workflow to see its jobs and their steps."
      data={view?.nodes}
      actions={
        <>
          {view?.open ? (
            <Button variant="ghost" onClick={() => setVariable('workflow', [])}>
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
          title="No machine time to show"
          why={[
            'The time is counted from the jobs of the runs in the selected time range. What is very small beside the rest is part of “Everything else”.',
            ...lines,
          ]
            .filter(Boolean)
            .join(' ')}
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
                ? `Machine time of ${view.open.label} by job and step`
                : 'Machine time by workflow and kind of step'
            }
            kind="seconds"
            say={duration}
            nodes={view.boxes}
            {...(view.open ? {} : { onPick: pick })}
          />
          <Kinds nodes={view.flows} />
          <Evidence lines={lines} />
        </div>
      )}
    </Cell>
  )
}

type SuggestionsProps = { tuning: TuningRead; first: boolean; route: TuningRoute; size: PanelSize }

/** The changes worth making, the one that saves the most first. */
export const Suggestions = ({ tuning, first, route, size }: SuggestionsProps) => {
  const { data, arg } = tuning
  const scope = useMemo(() => ({ repo: route.only, workflow: route.workflow }), [route.only, route.workflow])
  const rows = useMemo(() => (data?.suggestions ?? []).filter(inScope(scope)), [data, scope])
  return (
    <Cell
      id="tuning-next"
      title="By waiting saved"
      size={size}
      meta={rows.length > 0 ? plural(rows.length, 'change') : undefined}
      info="Changes to the workflow files. Each one is measured against today, so two of them together can save less than their sum. Nothing is changed for you."
      data={rows}
      actions={
        <>
          <RouteLink to={href({ name: 'tuning', tab: 'what-if' })}>Try a change of your own</RouteLink>
          <CsvLink to={tuningCsv(arg)} part={Boolean(route.only ?? route.workflow)} />
        </>
      }
    >
      {first || !data || (rows.length === 0 && stillReading(data) > 0) ? (
        <Skeleton lines={8} />
      ) : isWithoutFile(route.workflow) ? (
        <NoFile />
      ) : rows.length === 0 ? (
        <NothingFound
          title="No change is worth making here"
          why="A change is listed when it saves at least 10 seconds and 5% of a run, or 5% of its cost, and enough runs back the estimate."
          seen={seenJobs(data.coverage, readsLine(data.reads))}
        />
      ) : (
        <div className="tn-changes">
          <FigureHead />
          <ol className="open-list">
            {rows.map((s) => (
              <SuggestionItem key={s.id} s={s} within={scope} columns />
            ))}
          </ol>
        </div>
      )}
    </Cell>
  )
}

type NextViewProps = { route: TuningRoute; tuning: TuningRead; lines: string[] }

/** The changes worth making beside the place the machine time goes, both narrowed by the same choice of workflow. */
export const NextView = ({ route, tuning, lines }: NextViewProps) => {
  const { data, isLoading } = tuning
  const first = useFirstLoad(isLoading, data !== undefined)
  const room = useRoomForLists(ROOM_ROWS)
  const size = room ? 'fill' : 'grow'
  const nothing =
    !first && data !== undefined && data.suggestions.length === 0 && data.map.workflows.length === 0
  if (nothing) return <Suggestions tuning={tuning} first={first} route={route} size="fill" />
  return (
    <div className={`panel-frame pf-halves${room ? '' : ' is-whole'}`}>
      <Suggestions tuning={tuning} first={first} route={route} size={size} />
      <TimePanel data={data} first={first} route={route} lines={lines} size={size} />
    </div>
  )
}
