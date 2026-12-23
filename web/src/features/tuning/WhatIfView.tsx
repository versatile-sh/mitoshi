import { useMemo, useState, type ComponentProps } from 'react'
import { replacePlace } from '../../app/address'
import { useConfig } from '../../app/config'
import type { PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { exact } from '../../lib/chart/forms/exact'
import { duration, pct, plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { toProblem } from '../../lib/problem'
import {
  Button,
  Cell,
  Chip,
  ClipLink,
  ErrorState,
  Icon,
  RouteLink,
  Segmented,
  SelectField,
  Skeleton,
  Stat,
  StatGrid,
  Switch,
  Table,
  Td,
  Th,
  useFirstLoad,
} from '../../ui'
import { money } from '../cost/derive'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, NothingInRange, routeAction } from '../onboarding/empty'
import { JobControls, type Changes } from './JobControls'
import { effectsOf, inScope, reasonBrief, reasonText, type Rate } from './report'
import { Timeline } from './Timeline'
import { useTuning, useWhatIf } from './tuningApi'
import {
  answerOf,
  editLabel,
  editText,
  editsOf,
  errorLine,
  holds,
  ideaTitle,
  offered,
  savingOf,
  toggled,
  type Edit,
  type Idea,
  type ModelJob,
  type Plan,
  type WhatIf,
} from './whatif'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>
type StatDelta = NonNullable<ComponentProps<typeof Stat>['delta']>

const modelRoute = (repo: string, workflow: string, edits: string[] = []): TuningRoute => ({
  name: 'tuning',
  tab: 'what-if',
  only: repo,
  workflow,
  ...(edits.length ? { edits } : {}),
})

const listRoute = (only?: string): TuningRoute => ({
  name: 'tuning',
  tab: 'what-if',
  ...(only ? { only } : {}),
})

/** The least height of the window, in rem, under which the panels are whole and the page scrolls: four figures, a dozen jobs and the ideas beside them. */
const ROOM_ROWS = 54

const perMonth = (r: Rate): string => (r.perMonth > 0 ? exact('count', Math.round(r.perMonth)) : 'n/a')

const Models = ({ route }: { route: TuningRoute }) => {
  const { data, isLoading, isError, error, refetch } = useTuning(route.only)
  const first = useFirstLoad(isLoading, data !== undefined)
  const rows = useMemo(
    () =>
      (data?.workflows ?? [])
        .filter(inScope({ repo: route.only }))
        .toSorted((a, b) => Number(a.reason !== '') - Number(b.reason !== '')),
    [data, route.only],
  )
  return (
    <Cell
      id="tuning-models"
      title="Choose a workflow"
      span="full"
      size="fill"
      info="A workflow can be tried once three of its runs in the range had the same jobs and those jobs explain the time the runs took within 10%."
      data={rows}
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : first || !data ? (
        <Skeleton lines={8} />
      ) : rows.length === 0 ? (
        <NothingInRange
          title="No workflow ran in this range"
          why="A model is made from the runs of the selected time range."
        />
      ) : (
        <div className="pf-slot">
          <Table label="Workflows that can be tried" className="tn-models" density="tight" sticky stack>
            <thead>
              <tr>
                <th scope="col">Workflow</th>
                <Th num tip="At the pace of the range.">
                  Runs in 30 days
                </Th>
                <Th num tip="The median of the runs the model is made from.">
                  Wall time
                </Th>
                <Th num tip="How far the model is from the measured wall time.">
                  Model error
                </Th>
                <th scope="col">What if</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((w) => (
                <tr key={`${w.repo}/${w.workflow}`}>
                  <Td className="col-main">
                    {w.reason ? (
                      <span className="pf-name">
                        <span className="dt-name clip">{w.workflow}</span>
                        <span className="pf-sub clip">{w.repo}</span>
                      </span>
                    ) : (
                      <span className="pf-name">
                        <ClipLink
                          className="dt-name row-link"
                          to={href(modelRoute(w.repo, w.workflow))}
                          tip={`Try changes to ${w.workflow} of ${w.repo}`}
                        >
                          {w.workflow}
                        </ClipLink>
                        <span className="pf-sub clip">{w.repo}</span>
                      </span>
                    )}
                  </Td>
                  <Td className="col-num mono" label="Runs in 30 days">
                    {perMonth(w.rate)}
                  </Td>
                  <Td className="col-num mono" label="Wall time">
                    {w.check.wallS > 0 ? duration(w.check.wallS) : <span className="muted">n/a</span>}
                  </Td>
                  <Td className="col-num mono" label="Model error">
                    {w.reason ? <span className="muted">n/a</span> : pct(w.check.errorPct, 1)}
                  </Td>
                  <Td className="col-text" label="What if">
                    {w.reason ? (
                      <ClipText className="muted" tip={reasonText(w.reason)}>
                        {reasonBrief(w.reason)}
                      </ClipText>
                    ) : (
                      `Made from ${plural(w.check.runs, 'run')}`
                    )}
                  </Td>
                </tr>
              ))}
            </tbody>
          </Table>
        </div>
      )}
    </Cell>
  )
}

const deltaOf = (now: number, next: number, say: (v: number) => string, neutral = false): StatDelta => {
  const d = next - now
  if (say(Math.abs(d)) === say(0)) return { text: 'no change', tone: 'neutral' }
  const share = now > 0 && !neutral ? `, ${pct((100 * Math.abs(d)) / now)}` : ''
  return {
    text: `${say(Math.abs(d))}${share} ${d < 0 ? 'less' : 'more'}`,
    tone: neutral ? 'neutral' : d < 0 ? 'ok' : 'danger',
  }
}

const Figures = ({ data, after }: { data: WhatIf | null; after: Plan | null }) => {
  const today = data?.today ?? null
  const shown = after ?? today
  const month = data && data.rate.perMonth > 0 ? data.rate.perMonth : 0
  const figure = (
    pick: (p: Plan) => number,
    say: (v: number) => string,
    calm: string,
    neutral = false,
  ): { value: string; sub: string; delta?: StatDelta } => {
    if (!today || !shown) return { value: '–', sub: ' ' }
    if (!after) return { value: say(pick(today)), sub: calm }
    return {
      value: say(pick(after)),
      sub: `Today ${say(pick(today))}`,
      delta: deltaOf(pick(today), pick(after), say, neutral),
    }
  }
  return (
    <StatGrid>
      <Stat
        id="tuning-wall"
        title="Wall time"
        info="From the start of the run to the end of its last job, as the model plans it."
        {...figure((p) => p.wallS, duration, data ? `The runs took ${duration(data.check.wallS)}` : '')}
      />
      <Stat
        id="tuning-cost"
        title="Cost of a run"
        info="Every job rounded up to a full minute, at the prices set in Mitoshi."
        {...figure(
          (p) => p.costMicros,
          money,
          today && month > 0 ? `${money(today.costMicros * month)} in 30 days` : 'Every job in full minutes',
        )}
      />
      <Stat
        id="tuning-runner-time"
        title="Runner time"
        info="The time of all machines of the run together."
        {...figure(
          (p) => p.runnerS,
          duration,
          today && month > 0 ? `${duration(today.runnerS * month)} in 30 days` : 'All machines together',
        )}
      />
      <Stat
        id="tuning-machines"
        title="Machines at once"
        info="The most machines that work at the same moment. More of them can wait longer when the runners are at their limit."
        {...figure((p) => p.machines, String, 'At the busiest moment', true)}
      />
    </StatGrid>
  )
}

const monthLine = (today: Plan, after: Plan, rate: Rate): string => {
  if (rate.perMonth <= 0) return ''
  const wall = (today.wallS - after.wallS) * rate.perMonth
  const cost = (today.costMicros - after.costMicros) * rate.perMonth
  const parts = [
    ...(Math.abs(wall) >= 60 ? [`${duration(Math.abs(wall))} ${wall > 0 ? 'less' : 'more'} waiting`] : []),
    ...(Math.abs(cost) >= 10_000 ? [`${money(Math.abs(cost))} ${cost > 0 ? 'less' : 'more'} to pay`] : []),
  ]
  return parts.length ? `In 30 days, at ${perMonth(rate)} runs: ${parts.join(' and ')}.` : ''
}

const Path = ({ label, ids }: { label: string; ids: string[] }) => (
  <div className="wi-path">
    <span className="muted">{label}</span>
    <ol>
      {ids.map((id, i) => (
        <li key={id} className="mono">
          {i > 0 ? <Icon name="chevron-right" size={12} /> : null}
          {id}
        </li>
      ))}
    </ol>
  </div>
)

const IdeaList = ({ ideas, changes }: { ideas: Idea[]; changes: Changes }) => (
  <>
    <ul className="wi-ideas">
      {ideas.map((i) => {
        const own = editsOf(i.edits)
        const next = toggled(changes.edits, own)
        return (
          <li key={i.edits.join(' ')}>
            <Switch
              label={ideaTitle(i)}
              checked={holds(changes.edits, own)}
              onChange={() => changes.change(changes.offers(next) ? next : own)}
            />
            <span className="wi-effects">
              {effectsOf(savingOf(i)).map((e) => (
                <span key={e.key} className={`tn-effect tone-${e.tone}`}>
                  {e.text}
                </span>
              ))}
            </span>
          </li>
        )
      })}
    </ul>
    <p className="pf-note">Each effect is measured alone, against today. Try several to see them together.</p>
  </>
)

const hardest = (jobs: readonly ModelJob[]): ModelJob | undefined =>
  jobs.toSorted((a, b) => b.ceilingS - a.ceilingS)[0]

const about = (j: ModelJob): string => {
  const base = `Takes ${duration(j.durationS)}${j.machines > 1 ? ` on the slowest of ${j.machines} machines` : ''} on ${j.class || 'an unknown runner'}`
  return j.ceilingS >= 1
    ? `${base}. If it took no time, the run would end ${duration(j.ceilingS)} sooner: no change to it can give more.`
    : `${base}. Other jobs take as long beside it, so making it faster does not end the run sooner.`
}

const Model = ({ repo, workflow, edits: texts }: { repo: string; workflow: string; edits: string[] }) => {
  const sample = useConfig().mode === 'demo'
  const edits = useMemo(() => editsOf(texts), [texts])
  const result = useWhatIf(repo, workflow, sample ? [] : edits.map(editText))
  const data = result.data?.repo === repo && result.data.workflow === workflow ? result.data : null
  const first = useFirstLoad(result.isLoading || (result.asking && !data), data !== null)
  const [side, setSide] = useState<'ideas' | 'job' | null>(null)
  const [chosen, setChosen] = useState<string | null>(null)
  const room = useRoomForLists(ROOM_ROWS)
  const size = room ? 'fill' : 'grow'
  const answer = data ? answerOf(data, edits) : null
  const after = answer?.after ?? null
  const change = (next: Edit[]): void => replacePlace(href(modelRoute(repo, workflow, next.map(editText))))
  const changes: Changes = {
    edits,
    offers: (next) => (data ? offered(data, next, sample) : false),
    change,
  }
  const failed = result.isError ? toProblem(result.error) : null
  if (failed && !data)
    return (
      <Cell
        id="tuning-model"
        title="When each job works"
        span="full"
        size="fill"
        actions={
          edits.length > 0 ? (
            <Button variant="ghost" onClick={() => change([])}>
              Clear the changes
            </Button>
          ) : null
        }
      >
        <ErrorState error={result.error} onRetry={() => void result.refetch()} />
      </Cell>
    )
  if (data?.reason)
    return (
      <Cell id="tuning-model" title="When each job works" span="full" size="fill">
        <GuidedEmpty
          title={`${workflow} cannot be tried in this range`}
          why={`${reasonText(data.reason)}. ${data.check.considered > 0 ? `${plural(data.check.considered, 'run')} that succeeded were looked at. ` : ''}A wider time range can give the model more runs.`}
          action={routeAction(listRoute(repo), 'Choose another workflow')}
        />
      </Cell>
    )
  const today = data?.today ?? null
  const shownSide = side ?? (data && data.ideas.length === 0 ? 'job' : 'ideas')
  const job = data ? (data.jobs.find((j) => j.id === chosen) ?? hardest(data.jobs)) : undefined
  const said = failed
    ? failed.detail || failed.title
    : edits.length === 0
      ? 'This is a run as it is today. Try an idea, or choose a job to change it.'
      : today && after
        ? monthLine(today, after, data?.rate ?? { runs: 0, days: 0, perMonth: 0 })
        : 'The sample data does not hold the answer to these changes together.'
  return (
    <div className="fill-host">
      <Figures data={data} after={after} />
      <div className={`panel-frame wi-frame${room ? '' : ' is-whole'}`}>
        <Cell
          id="tuning-model"
          title="When each job works"
          size={size}
          info="One bar for each job, from its first machine to its last. A job on the critical path delays the run when it takes longer."
          busy={result.asking && result.currentData === undefined && !first}
          data={after?.legs ?? today?.legs}
          actions={
            <Button variant="ghost" disabled={edits.length === 0} onClick={() => change([])}>
              Clear the changes
            </Button>
          }
        >
          {first || !data || !today ? (
            <Skeleton lines={8} />
          ) : (
            <div className="pf-slot">
              <div className="wi-made">
                <p className={failed ? 'wi-said is-refused' : 'wi-said'} role="status">
                  {said}
                </p>
                {edits.length > 0 ? (
                  <ul aria-label="Changes made">
                    {edits.map((e) => (
                      <li key={editText(e)}>
                        <Chip
                          removeLabel={`Undo: ${editLabel(e)}`}
                          onRemove={() => {
                            const next = edits.filter((x) => x !== e)
                            change(changes.offers(next) ? next : [])
                          }}
                        >
                          {editLabel(e)}
                        </Chip>
                      </li>
                    ))}
                  </ul>
                ) : null}
              </div>
              <Timeline
                today={today}
                after={after}
                chosen={shownSide === 'job' ? (job?.id ?? null) : null}
                onChoose={(id) => {
                  setChosen(id)
                  setSide('job')
                }}
              />
              <section className="wi-part" aria-labelledby="wi-critical">
                <h4 id="wi-critical">Critical path</h4>
                <Path label={after ? 'Today' : 'The jobs that set the wall time'} ids={today.critical} />
                {after ? <Path label="With the changes" ids={after.critical} /> : null}
              </section>
              {answer && answer.assumptions.length > 0 ? (
                <section className="wi-part" aria-labelledby="wi-assumed">
                  <h4 id="wi-assumed">What this assumes</h4>
                  <ul className="wi-assumed">
                    {answer.assumptions.map((a) => (
                      <li key={a}>{a}</li>
                    ))}
                  </ul>
                </section>
              ) : null}
              <section className="wi-part" aria-labelledby="wi-error">
                <h4 id="wi-error">How close the model is</h4>
                <p className="pf-note">{errorLine(data.check)}</p>
              </section>
            </div>
          )}
        </Cell>
        <Cell
          id="tuning-change"
          title={shownSide === 'job' ? 'Change a job' : 'Ideas to try'}
          size={size}
          data={data?.ideas}
          actions={
            <Segmented
              label="What to try"
              value={shownSide}
              options={[
                { value: 'ideas', label: `Ideas ${data?.ideas.length ?? 0}` },
                { value: 'job', label: 'One job' },
              ]}
              onChange={setSide}
            />
          }
        >
          {first || !data ? (
            <Skeleton lines={8} />
          ) : shownSide === 'ideas' ? (
            <div className="wi-form">
              {data.ideas.length > 0 ? (
                <IdeaList ideas={data.ideas} changes={changes} />
              ) : (
                <GuidedEmpty
                  title="No idea is worth trying"
                  why="An idea is listed when it saves at least 10 seconds and 5% of a run, or 5% of its cost."
                  action={{ kind: 'button', label: 'Change a job by hand', onClick: () => setSide('job') }}
                />
              )}
              <p className="pf-note">
                The YAML of the changes worth making is under{' '}
                <RouteLink className="goes" to={href({ name: 'tuning', only: repo, workflow })}>
                  Next changes
                </RouteLink>
                .
              </p>
            </div>
          ) : job ? (
            <div className="wi-form">
              <SelectField
                label="Job"
                value={job.id}
                options={data.jobs.map((j) => ({
                  value: j.id,
                  label: j.critical ? `${j.name} (on the critical path)` : j.name,
                }))}
                onChange={setChosen}
              />
              <p className="pf-note">{about(job)}</p>
              <JobControls key={job.id} job={job} jobs={data.jobs} ideas={data.ideas} changes={changes} />
              {sample ? (
                <p className="pf-note">
                  The sample data holds the answers to some changes: only those are offered.
                </p>
              ) : null}
            </div>
          ) : null}
        </Cell>
      </div>
    </div>
  )
}

/** What a change to a workflow would do to its wall time, its critical path and its cost, from a model that is checked against its runs. */
export const WhatIfView = ({ route }: { route: TuningRoute }) =>
  route.only && route.workflow ? (
    <Model
      key={`${route.only}/${route.workflow}`}
      repo={route.only}
      workflow={route.workflow}
      edits={route.edits ?? []}
    />
  ) : (
    <Models route={route} />
  )
