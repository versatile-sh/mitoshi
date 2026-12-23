import { useMemo, useState } from 'react'
import { go } from '../../app/navigate'
import { href, runHref } from '../../app/route'
import { TimeSeries } from '../../lib/chart'
import { DAY } from '../../lib/chart/chartKit'
import { plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { usePrefs } from '../../lib/prefs'
import {
  Cell,
  Empty,
  ErrorState,
  Page,
  Picker,
  RelativeTime,
  Segmented,
  Skeleton,
  Table,
  Td,
  Th,
  type PickerOption,
} from '../../ui'
import '../bounded.css'
import { CsvButton } from '../e2e/csv'
import '../e2e/e2e.css'
import { useE2EScope } from '../e2e/e2eApi'
import { Missing, RowName, usePaged } from '../e2e/parts'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, NoFollowedRepos, useWidenAction } from '../onboarding/empty'
import { KEEP_HISTORY_COMMAND } from '../onboarding/snippets'
import { useOverview } from '../overview/api'
import { viewTitle } from './derive'
import {
  keyOf,
  linesOf,
  measured,
  MOST_LINES,
  newestOf,
  workflowName,
  type Measure,
  type Newest,
} from './fleet'
import './interface.css'
import { paths, useFleetInterfaceQuery } from './interfaceApi'
import { setUpInterface, SeverityMark, tipOf, Usage } from './parts'
import { ACCESSIBILITY, INTERFACE } from './sources'
import type { FleetInterface, FleetRule, FleetView } from './types'

const ALL = ''
const REST = 'Open a run to see all of it.'

type InRun = { repo: string; run_id: number; run_attempt: number }

const runOf = ({ repo, run_id, run_attempt }: InRun) => ({ repo, id: run_id, attempt: run_attempt })

const toView = (v: FleetView): string =>
  runHref(runOf(v), { tab: 'tests', tests: { tool: INTERFACE, page: v.view } })

const toRule = (r: FleetRule): string =>
  runHref(runOf(r), { tab: 'tests', tests: { tool: ACCESSIBILITY, rule: [r.id] } })

const toRun = ({ repo, latest }: Newest): string | null =>
  latest &&
  runHref(
    { repo, id: latest.run_id, attempt: latest.run_attempt },
    { tab: 'tests', tests: { tool: latest.total ? INTERFACE : ACCESSIBILITY } },
  )

const upper = (room: boolean) =>
  room
    ? ({ size: 'm' } as const)
    : ({ size: 'flow', reason: 'without room the page scrolls and every list is whole' } as const)

const measureLabel: Record<Measure, string> = { use: 'In use', problems: 'Problems' }

const measureTitle: Record<Measure, string> = {
  use: 'Controls in use',
  problems: 'Accessibility problems',
}

const measureInfo: Record<Measure, string> = {
  use: 'The part of the controls in front of the tests that at least one test used, in the last run of each day on the default branch. One line for each workflow.',
  problems:
    'The accessibility problems on the views that the tests checked, in the last run of each day on the default branch. One line for each workflow.',
}

const Trend = ({ data, fleet, room }: { data: FleetInterface; fleet: boolean; room: boolean }) => {
  const { timezone } = usePrefs()
  const [picked, setPicked] = useState<Measure>('use')
  const { has, measure, lines } = useMemo(() => {
    const some = measured(data.trend)
    const shown = some.find((m) => m === picked) ?? some[0] ?? 'use'
    return { has: some, measure: shown, lines: linesOf(data, shown, fleet, timezone) }
  }, [data, picked, fleet, timezone])
  return (
    <Cell
      id="interface-trend"
      {...upper(room)}
      body="chart"
      title={measureTitle[measure]}
      info={measureInfo[measure]}
      meta={data.repos.length > MOST_LINES ? `the ${MOST_LINES} workflows with the most controls` : undefined}
      actions={
        has.length > 1 ? (
          <Segmented<Measure>
            label="What the chart shows"
            value={measure}
            options={has.map((m) => ({ value: m, label: measureLabel[m] }))}
            onChange={setPicked}
          />
        ) : undefined
      }
    >
      {lines ? (
        <TimeSeries
          label={`${measureTitle[measure]} by day`}
          axis={lines.axis}
          size={DAY}
          series={lines.series}
          form="line"
          kind={measure === 'use' ? 'percent' : 'count'}
        />
      ) : (
        <Empty title="No run to draw" />
      )}
    </Cell>
  )
}

const newestText = ({ latest, move, runs }: Newest): string =>
  [
    latest?.total ? `${latest.total.used} of ${plural(latest.total.controls, 'control')}` : '',
    move ? `${move.way} ${move.text}` : '',
    latest && latest.problems !== null ? plural(latest.problems, 'problem') : '',
    plural(runs, 'run'),
  ]
    .filter(Boolean)
    .join(' · ')

const NewestRows = ({ rows, fleet }: { rows: readonly Newest[]; fleet: boolean }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { shown, more } = usePaged(rows)
  return (
    <>
      <Table className="ln-table e2e-table ui-newest" label="Newest run of each workflow" sticky>
        <thead>
          <tr>
            <Th>Workflow</Th>
            <Th className="ui-w-use">In use</Th>
            <Th num className="e2e-w-num e2e-opt-attempts">
              Problems
            </Th>
            <Th num className="e2e-w-num e2e-opt-project">
              Run
            </Th>
          </tr>
        </thead>
        <tbody>
          {shown.map((r) => {
            const { latest, color } = r
            return (
              <tr key={keyOf(r)}>
                <Td label="Workflow">
                  <span className="dt-cell">
                    <span
                      className="ui-line"
                      style={{ ['--c' as string]: color ?? 'transparent' }}
                      aria-hidden
                    />
                    <RowName
                      to={toRun(r)}
                      tip={tipOf(workflowName(r, true), newestText(r))}
                      sub={newestText(r)}
                    >
                      {workflowName(r, fleet)}
                    </RowName>
                  </span>
                </Td>
                <Td label="In use" className="ui-use">
                  {latest?.total ? (
                    <Usage count={latest.total} move={r.move} />
                  ) : (
                    <Missing how="The newest run left no interface file." />
                  )}
                </Td>
                <Td label="Problems" className="col-num mono e2e-opt-attempts">
                  {latest?.problems ?? <Missing how="No accessibility tool checked the newest run." />}
                </Td>
                <Td label="Run" className="col-num mono e2e-opt-project">
                  {latest?.at ? <RelativeTime at={latest.at} now={now} /> : '–'}
                </Td>
              </tr>
            )
          })}
        </tbody>
      </Table>
      {more}
    </>
  )
}

const RepoTd = ({ repo }: { repo: string }) => (
  <Td label="Repository" className="e2e-opt-signs">
    <ClipText className="ln-quiet" tabbable={false}>
      {repo}
    </ClipText>
  </Td>
)

const RepoTh = () => <Th className="ui-w-repo e2e-opt-signs">Repository</Th>

const ViewList = ({ views, fleet }: { views: readonly FleetView[]; fleet: boolean }) => {
  const { shown, more } = usePaged(views, REST)
  return (
    <>
      <Table className="ln-table e2e-table" label="Least covered views" sticky>
        <thead>
          <tr>
            <Th>View</Th>
            {fleet ? <RepoTh /> : null}
            <Th className="ui-w-use">In use</Th>
          </tr>
        </thead>
        <tbody>
          {shown.map((v) => (
            <tr key={`${keyOf(v)} ${v.view}`}>
              <Td label="View">
                <RowName
                  to={toView(v)}
                  repo={fleet ? v.repo : undefined}
                  tip={tipOf(
                    v.view,
                    `${workflowName(v, true)}, ${v.used} of ${plural(v.controls, 'control')} in use`,
                  )}
                  sub={`${v.used} of ${plural(v.controls, 'control')}`}
                >
                  {viewTitle(v.view)}
                </RowName>
              </Td>
              {fleet ? <RepoTd repo={v.repo} /> : null}
              <Td label="In use" className="ui-use">
                <Usage count={v} />
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {more}
    </>
  )
}

const RuleList = ({ rules, fleet }: { rules: readonly FleetRule[]; fleet: boolean }) => {
  const { shown, more } = usePaged(rules, REST)
  return (
    <>
      <Table className="ln-table e2e-table" label="Accessibility rules, the most frequent first" sticky>
        <thead>
          <tr>
            <Th>Rule</Th>
            {fleet ? <RepoTh /> : null}
            <Th className="ui-w-severity e2e-opt-attempts">Severity</Th>
            <Th
              num
              className="e2e-w-num"
              tip="In how many of the runs that checked pages the rule found something."
            >
              Runs
            </Th>
            <Th num className="e2e-w-tight" tip="How many problems the newest run has of it.">
              Now
            </Th>
          </tr>
        </thead>
        <tbody>
          {shown.map((r) => (
            <tr key={`${keyOf(r)} ${r.tool} ${r.id}`}>
              <Td label="Rule">
                <RowName
                  to={toRule(r)}
                  repo={fleet ? r.repo : undefined}
                  tip={tipOf(r.title, [workflowName(r, true), r.id, r.tool].join(' · '))}
                  sub={r.id}
                >
                  {r.title}
                </RowName>
              </Td>
              {fleet ? <RepoTd repo={r.repo} /> : null}
              <Td label="Severity" className="e2e-opt-attempts">
                <SeverityMark severity={r.severity} />
              </Td>
              <Td label="Runs" className="col-num mono">
                {r.runs} of {r.checked}
              </Td>
              <Td label="Now" className="col-num mono">
                {r.problems || '–'}
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {more}
    </>
  )
}

/** Why there is nothing to say about the interface yet, and what to do. */
export const Nothing = ({ id, kept }: { id?: string; kept: boolean }) => {
  const widen = useWidenAction()
  return (
    <Cell title="Interface" size="fill" body="list" {...(id ? { id } : {})}>
      {kept ? (
        <GuidedEmpty
          title="No run in this time range says anything about the interface"
          why="Let your browser tests note which controls they use, or keep the result of axe or pa11y, and upload the files as an artifact. Each new run is added here."
          action={widen ?? setUpInterface}
        />
      ) : (
        <GuidedEmpty
          title="This server keeps no test history"
          why="The interface over time is read from the store. Start Mitoshi with one, and each new run is added."
          action={{ kind: 'command', code: KEEP_HISTORY_COMMAND, label: 'keep history command' }}
        />
      )}
    </Cell>
  )
}

const coverageOf = (data: FleetInterface): string =>
  [
    plural(data.runs, 'run'),
    data.runs_partial > 0 ? `${data.runs_partial} partial` : '',
    data.truncated ? 'older runs left out' : '',
  ]
    .filter(Boolean)
    .join(', ')

/** The controls in use over time, the newest runs, the least covered views and the problems that come back. */
export const Panels = ({ data, repo }: { data: FleetInterface; repo: string }) => {
  const room = useRoomForLists()
  const scope = useE2EScope(repo)
  const fleet = !repo
  const newest = useMemo(() => newestOf(data.repos), [data])
  const checked = data.repos.some((r) => r.latest && r.latest.problems !== null)
  return (
    <>
      <div className="ui-pair">
        <Trend data={data} fleet={fleet} room={room} />
        <Cell
          id="interface-newest"
          {...upper(room)}
          body="list"
          title="Newest runs"
          info="The controls in use in the newest run of each workflow on the default branch, the smallest share first. The arrow says how far it moved since the first run of the time range. A partial run lacks a machine or an artifact, or has failed tests. A row opens the run."
          meta={coverageOf(data)}
        >
          <NewestRows rows={newest} fleet={fleet} />
        </Cell>
      </div>
      <div className={`panel-frame ui-lists${room ? '' : ' is-whole'}`}>
        <Cell
          id="interface-views"
          size={room ? 'fill' : 'grow'}
          body="list"
          scroll={room}
          title="Least covered views"
          info="The views of the newest run of each workflow, the smallest share of used controls first. A row opens the map of the view."
          meta={plural(data.views.length, 'view')}
          actions={
            data.views.length > 0 ? (
              <CsvButton path={paths.fleet} params={{ ...scope, list: 'views' }} name="the views" />
            ) : undefined
          }
        >
          {data.views.length > 0 ? (
            <ViewList views={data.views} fleet={fleet} />
          ) : (
            <GuidedEmpty
              title="No interface file in these runs"
              why="The script of the guide notes which controls a test has in front of it and which it uses."
              action={setUpInterface}
            />
          )}
        </Cell>
        <Cell
          id="interface-rules"
          size={room ? 'fill' : 'grow'}
          body="list"
          scroll={room}
          title="Recurring problems"
          info="Accessibility rules by the number of runs in which they found something. A row opens the problems in the newest run that has them."
          meta={plural(data.rules.length, 'rule')}
          actions={
            data.rules.length > 0 ? (
              <CsvButton path={paths.fleet} params={{ ...scope, list: 'rules' }} name="the rules" />
            ) : undefined
          }
        >
          {data.rules.length > 0 ? (
            <RuleList rules={data.rules} fleet={fleet} />
          ) : checked ? (
            <Empty title="No problem found">
              The tools found nothing in these runs. They see only a part of what can be wrong.
            </Empty>
          ) : (
            <GuidedEmpty
              title="No accessibility result in these runs"
              why="Check your pages with axe or pa11y in the tests you have and keep the JSON that these tools write."
              action={setUpInterface}
            />
          )}
        </Cell>
      </div>
    </>
  )
}

const Body = ({ repo }: { repo: string }) => {
  const query = useFleetInterfaceQuery(useE2EScope(repo))
  const data = query.currentData ?? query.data
  if (!data)
    return (
      <Cell title="Interface" size="fill" body="list">
        {query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : (
          <Skeleton lines={10} />
        )}
      </Cell>
    )
  return data.repos.length > 0 ? <Panels data={data} repo={repo} /> : <Nothing kept={data.stored_history} />
}

/** The interface of the followed repositories over time: the share of controls in use, the views that need a test most, and the accessibility rules that come back. It opens no repository by itself. */
export const InterfacePage = ({ repo = ALL }: { repo?: string }) => {
  const { data: overview } = useOverview()
  const repos = useMemo(() => (overview?.repos ?? []).map((r) => r.repo).toSorted(), [overview])
  const options = useMemo<PickerOption[]>(
    () => [{ value: ALL, text: 'All repositories' }, ...repos.map((r) => ({ value: r, text: r }))],
    [repos],
  )
  if (overview !== undefined && repos.length === 0)
    return (
      <Page title="Interface" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="Interface"
      subtitle="Which controls of the interface the browser tests use, and which accessibility problems the pages have, read from files that the tests leave."
      width="wide"
      actions={
        <Picker
          label="Repository"
          triggerName={null}
          triggerClassName={repo ? 'chip-btn is-set' : 'chip-btn'}
          trigger={
            <>
              <span className="chip-key">Repository</span>
              <span className="chip-value">{repo || 'All'}</span>
            </>
          }
          options={options}
          value={repo}
          searchable
          onSelect={(v) => go(href({ name: 'interface', ...(v ? { repo: v } : {}) }))}
        />
      }
    >
      <div className="page-body fill-host" key={repo}>
        <Body repo={repo} />
      </div>
    </Page>
  )
}
