import { useMemo, type ReactNode } from 'react'
import { replacePlace } from '../../app/address'
import { go } from '../../app/navigate'
import { deliveryLists, type DeliveryList, type PerformanceRoute } from '../../app/performance'
import { href, runHref } from '../../app/route'
import { TimeSeries } from '../../lib/chart'
import { dateTime, duration, plural, shortSha } from '../../lib/format'
import { useNow } from '../../lib/now'
import {
  Badge,
  Cell,
  ClipLink,
  CodeBlock,
  ErrorState,
  KeyValueList,
  Page,
  Picker,
  RelativeTime,
  Segmented,
  Skeleton,
  Stat,
  StatGrid,
  Table,
  Td,
  Th,
  capped,
  useFirstLoad,
  type PanelSizing,
  type PickerOption,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, NothingInRange, docsAction } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { OutLink } from '../performance/OutLink'
import { atPanel, usePanelInView } from '../performance/panel'
import { RepoFilter } from '../performance/RepoFilter'
import { partialLine, readsLine } from '../performance/reads'
import {
  deployMeaning,
  deployName,
  deployText,
  failuresOf,
  outcomeLook,
  readings,
  span,
  type Delivery,
  type Deploy,
  type DeployedChange,
  type DeployKind,
  type DeployOption,
  type RepoDelivery,
} from './delivery'
import { deliveryCsv, type useDelivery } from './deliveryApi'
import type { Named } from './named'
import { useKeptDelivery } from './useKeptDelivery'
import '../performance/performance.css'
import './delivery.css'

type DeliveryRoute = Extract<PerformanceRoute, { name: 'delivery' }>
type Choose = (repo: string, deploy: string | null) => void

const LIST = 'delivery-list'
const ROWS = 20
const REPO_ROWS = 15

const at = (iso: string): string => dateTime(Date.parse(iso))

const listHref = (route: DeliveryRoute, list: DeliveryList): string => href({ ...route, list })

/** How often, how fast and how well changes are deployed. */
export const Figures = ({
  data,
  first,
  route,
}: {
  data: Delivery | undefined
  first: boolean
  route: DeliveryRoute
}) => {
  const r = data ? readings(data.now, data.before) : null
  const drill = (list: DeliveryList, label: string) => ({
    drill: { to: atPanel(listHref(route, list), LIST), label },
  })
  const value = (v: string | null | undefined): string => v ?? (first ? '–' : 'n/a')
  return (
    <StatGrid>
      <Stat
        id="delivery-frequency"
        title="Deploys"
        info="Deploys that ended well in the range, as a pace. One that was rolled back or reverted later still reached its users, so it counts here."
        value={value(r?.deploys.value)}
        sub={r?.deploys.sub ?? ''}
        {...(r?.deploys.value ? drill('deploys', 'List the deploys') : {})}
      />
      <Stat
        id="delivery-lead"
        title="Lead time for changes"
        info="From the first commit of a merged pull request to the end of the deploy that carried it: the median of the changes deployed in the range."
        value={value(r?.lead.value)}
        sub={r?.lead.sub ?? ''}
        {...(r?.lead.value ? drill('changes', 'List the changes') : {})}
      />
      <Stat
        id="delivery-failure"
        title="Change failure rate"
        info="Deploys that ended with an error, were rolled back, or carried a pull request that was reverted later, out of all that finished."
        value={value(r?.failures.value)}
        sub={r?.failures.sub ?? ''}
        {...(r?.failures.value && data && data.now.failures > 0
          ? drill('failures', 'List the failures')
          : {})}
      />
      <Stat
        id="delivery-restore"
        title="Time to restore"
        info="From the end of a failed deploy to the end of the next good one: the median. A failure nothing has followed yet has no time."
        value={value(r?.restore.value)}
        sub={r?.restore.sub ?? ''}
        {...(r?.restore.value ? drill('failures', 'List the failures') : {})}
      />
    </StatGrid>
  )
}

const kindNames: Record<DeployKind, string> = {
  environment: 'GitHub environments',
  workflow: 'Workflows',
  branch: 'Branches',
}

const optionsOf = (options: readonly DeployOption[], reset: string | null): PickerOption[] => [
  ...(reset ? [{ value: '', text: reset }] : []),
  ...options.map((o) => ({
    value: deployText(o),
    text: o.name,
    group: kindNames[o.kind],
    hint: `${o.count} seen${o.likely ? ', looks like a deploy' : ''}`,
  })),
]

const DeployPicker = ({
  report,
  personal,
  onChoose,
}: {
  report: RepoDelivery
  personal: boolean
  onChoose: Choose
}) => (
  <Picker
    label={`What counts as a deploy of ${report.repo}`}
    trigger={<span>{report.definition ? 'Change' : 'Choose'}</span>}
    options={optionsOf(report.options, personal ? 'As configured' : null)}
    {...(report.definition ? { value: deployText(report.definition) } : {})}
    searchable
    onSelect={(v) => onChoose(report.repo, v || null)}
  />
)

const measuresOf = [
  {
    key: 'Lead time',
    value: 'First commit of a merged pull request to the end of the deploy that carried it',
  },
  {
    key: 'Failed',
    value: 'Ended with an error, was rolled back, or carried a pull request that was reverted later',
  },
  { key: 'Restored', value: 'End of the failed deploy to the end of the next good one' },
]

/** The size of a panel that ends the page when nothing was counted, and is as tall as its content otherwise. */
const sizeOf = (last: boolean, reason: string): PanelSizing =>
  last ? { size: 'grow' } : { size: 'flow', reason }

const DefinitionPanel = ({
  report,
  personal,
  kept,
  lines,
  onChoose,
}: {
  report: RepoDelivery
  personal: boolean
  kept: boolean
  lines: string[]
  onChoose: Choose
}) => {
  const { definition, options, unread } = report
  const picker = <DeployPicker report={report} personal={personal} onChoose={onChoose} />
  const more = lines
    .filter(Boolean)
    .map((l) => ` ${l}`)
    .join('')
  return (
    <Cell
      id="delivery-definition"
      title="What counts as a deploy"
      span="full"
      {...sizeOf(
        definition === null,
        'A sentence, three definitions and sometimes a snippet: as tall as its text.',
      )}
      info="Every figure of this page is counted from this. Another choice changes all of them."
      data={definition}
      actions={definition && options.length > 0 ? picker : undefined}
    >
      {definition ? (
        <div className="pf-slot">
          <p className="delivery-meaning">{deployMeaning(definition)}</p>
          <KeyValueList items={measuresOf} />
          {personal ? (
            <div className="delivery-keep">
              <p className="pf-note">
                {kept
                  ? 'This choice is kept in this browser only. To make it the one of everybody, add it to the configuration:'
                  : 'This choice is part of the address. To make it the one of everybody, add it to the configuration:'}
              </p>
              <CodeBlock
                code={`delivery:\n  ${report.repo}: "${deployText(definition).replaceAll(/["\\]/g, '\\$&')}"`}
                label="Configuration of the deploy"
              />
            </div>
          ) : null}
          <Evidence lines={lines} />
        </div>
      ) : options.length > 0 ? (
        <GuidedEmpty
          title="Nobody said yet what a deploy is here"
          why={`${
            unread
              ? 'The token may not read the deployments of this repository.'
              : 'This repository has no GitHub deployment.'
          } Name the workflow or the branch that ships it, and the four figures are counted from its runs.${more}`}
          action={{ kind: 'form', form: picker }}
        />
      ) : (
        <GuidedEmpty
          title="Nothing here can count as a deploy"
          why={`A deploy is a GitHub deployment, a run of a workflow or a push to a branch, and none was found in the time that was read.${more}`}
          action={docsAction('guide/29-delivery.md', 'What can be a deploy')}
        />
      )}
    </Cell>
  )
}

/** The deploys and the lead time of each day or week. */
export const Charts = ({ data }: { data: Delivery }) => {
  const { axis, size } = useMemo(() => {
    const step = data.slotS * 1000
    const from = Date.parse(data.slots[0]?.at ?? data.since)
    return { size: step, axis: { from, to: from + step * Math.max(1, data.slots.length) } }
  }, [data])
  const every = data.slotS > 86_400 ? 'week' : 'day'
  return (
    <div className="pf-grid">
      <Cell
        id="delivery-deploys"
        title={`Deploys by ${every}`}
        size="m"
        info="Deploys by when they ended. Failed ones are those that ended with an error, were rolled back or carried a change that was reverted."
        data={data.slots}
      >
        {data.now.finished > 0 ? (
          <TimeSeries
            label={`Deploys by ${every}, good and failed`}
            axis={axis}
            size={size}
            form="stack"
            kind="count"
            series={[
              {
                key: 'bad',
                label: 'Failed',
                color: 'var(--failure)',
                values: data.slots.map((s) => s.bad),
                total: String(data.now.failures),
              },
              {
                key: 'good',
                label: 'Good',
                color: 'var(--chart-passed)',
                values: data.slots.map((s) => s.good),
                total: String(data.now.finished - data.now.failures),
              },
            ]}
          />
        ) : (
          <NothingInRange
            title="No deploy in this range"
            why="Deploys appear here once one finished inside the selected time range."
          />
        )}
      </Cell>
      <Cell
        id="delivery-lead-time"
        title="Lead time"
        size="m"
        info={`The median lead time of the changes deployed each ${every}. A ${every} without a deployed change has no bar.`}
        data={data.slots}
      >
        {data.now.leadP50 !== null ? (
          <TimeSeries
            label={`Median lead time of the changes deployed each ${every}`}
            axis={axis}
            size={size}
            form="bars"
            kind="seconds"
            series={[
              {
                key: 'lead',
                label: 'Median lead time',
                color: 'var(--viz-1)',
                values: data.slots.map((s) => s.lead),
              },
            ]}
          />
        ) : (
          <NothingInRange
            title="No deployed change in this range"
            why="A lead time needs a pull request that was merged and then carried by a deploy that ended well."
          />
        )}
      </Cell>
    </div>
  )
}

const figure = (v: string | null): ReactNode => v ?? <span className="muted">n/a</span>

const RepoRow = ({ r, route, onChoose }: { r: RepoDelivery; route: DeliveryRoute; onChoose: Choose }) => {
  const f = readings(r.now, null)
  return (
    <tr>
      <Td className="col-main">
        <ClipLink
          className="dt-name row-link"
          to={href({ name: 'delivery', only: r.repo, ...(route.list ? { list: route.list } : {}) })}
          tip={r.repo}
        >
          {r.repo}
        </ClipLink>
      </Td>
      <Td className="col-text" label="Counted from">
        {r.definition ? (
          <ClipText tip={deployMeaning(r.definition)}>{deployName(r.definition)}</ClipText>
        ) : r.options.length > 0 ? (
          <DeployPicker report={r} personal={false} onChoose={onChoose} />
        ) : (
          <span className="muted">Nothing found</span>
        )}
      </Td>
      <Td className="col-num mono" label="Deploys">
        {figure(f.deploys.value)}
      </Td>
      <Td className="col-num mono" label="Lead time">
        {figure(f.lead.value)}
      </Td>
      <Td className="col-num mono" label="Failed">
        {figure(f.failures.value)}
      </Td>
      <Td className="col-num mono" label="Restored in">
        {figure(f.restore.value)}
      </Td>
    </tr>
  )
}

/** The delivery of each repository, and what counts as a deploy of it. */
export const Repositories = ({
  data,
  route,
  lines,
  onChoose,
}: {
  data: Delivery
  route: DeliveryRoute
  lines: string[]
  onChoose: Choose
}) => {
  const { rows, hidden } = capped(data.repositories, REPO_ROWS)
  const missing = data.repositories.length - data.measured
  return (
    <Cell
      id="delivery-repositories"
      title="By repository"
      span="full"
      {...sizeOf(
        data.measured === 0,
        'The table is capped at 15 rows, so the panel is as tall as its rows and none is cut off.',
      )}
      info="What counts as a deploy of each repository, and its own four figures. The figures above add up the repositories that have one."
      data={data.repositories}
    >
      <div className="pf-slot">
        <Table label="Delivery by repository" className="delivery-repos" density="tight" sticky stack>
          <thead>
            <tr>
              <th scope="col">Repository</th>
              <th scope="col">Counted from</th>
              <Th num>Deploys</Th>
              <Th num>Lead time</Th>
              <Th num>Failed</Th>
              <Th num>Restored in</Th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <RepoRow key={r.repo} r={r} route={route} onChoose={onChoose} />
            ))}
          </tbody>
        </Table>
        {missing > 0 || hidden > 0 ? (
          <p className="pf-note">
            {missing > 0
              ? `${plural(missing, 'repository has', 'repositories have')} no GitHub deployment and nobody named another deploy, so the figures leave ${missing === 1 ? 'it' : 'them'} out. `
              : ''}
            {hidden > 0
              ? `The first ${REPO_ROWS} of ${data.repositories.length}. The CSV holds every one.`
              : ''}
          </p>
        ) : null}
        <Evidence lines={lines} />
      </div>
    </Cell>
  )
}

const DeployName = ({ d, named }: { d: Deploy; named: boolean }) => {
  const text = d.ref && d.ref !== d.sha ? `${d.ref} ${shortSha(d.sha)}` : shortSha(d.sha)
  const tip = `${d.repo}, ${d.ref ? `${d.ref}, ` : ''}commit ${shortSha(d.sha)}`
  return (
    <span className="pf-name">
      {d.run ? (
        <ClipLink className="dt-name mono row-link" to={runHref(d.run)} tip={`Open the run: ${tip}`}>
          {text}
        </ClipLink>
      ) : d.url ? (
        <OutLink className="dt-name mono row-link" to={d.url} tip={`Open on GitHub: ${tip}`}>
          {text}
        </OutLink>
      ) : (
        <ClipText className="dt-name mono" tip={tip}>
          {text}
        </ClipText>
      )}
      {named ? <span className="pf-sub clip">{d.repo}</span> : null}
    </span>
  )
}

const Deploys = ({ rows, named, failures }: { rows: Deploy[]; named: boolean; failures: boolean }) => {
  const now = useNow(60_000)
  return (
    <Table
      label={failures ? 'Deploys that failed' : 'Deploys'}
      className="delivery-deploys"
      density="tight"
      sticky
      stack
    >
      <thead>
        <tr>
          <th scope="col">Deploy</th>
          <th scope="col">Result</th>
          <Th num>Changes</Th>
          <Th num tip="From when it was asked for to when it ended.">
            Took
          </Th>
          <Th num tip="From the end of a failed deploy to the end of the next good one.">
            Restored in
          </Th>
          <Th num>Ended</Th>
        </tr>
      </thead>
      <tbody>
        {rows.map((d) => {
          const look = outcomeLook[d.outcome]
          return (
            <tr key={`${d.repo}/${d.id}/${d.at}`}>
              <Td className="col-main">
                <DeployName d={d} named={named} />
              </Td>
              <Td label="Result">
                <Badge tone={look.tone} title={look.why}>
                  {look.text}
                </Badge>
              </Td>
              <Td className="col-num mono" label="Changes">
                {d.changes}
              </Td>
              <Td className="col-num mono" label="Took">
                {duration((Date.parse(d.doneAt) - Date.parse(d.at)) / 1000)}
              </Td>
              <Td className="col-num mono" label="Restored in">
                {d.outcome === 'success' ? (
                  <span className="muted">–</span>
                ) : d.restoreS === null ? (
                  'Not yet'
                ) : (
                  span(d.restoreS)
                )}
              </Td>
              <Td className="col-num" label="Ended">
                <RelativeTime at={d.doneAt} now={now} />
              </Td>
            </tr>
          )
        })}
      </tbody>
    </Table>
  )
}

const Changes = ({ rows, named }: { rows: DeployedChange[]; named: boolean }) => {
  const now = useNow(60_000)
  return (
    <Table label="Changes that were deployed" className="delivery-changes" density="tight" sticky stack>
      <thead>
        <tr>
          <th scope="col">Change</th>
          <Th num tip="From the first commit to the merge.">
            To merge
          </Th>
          <Th num tip="From the merge to the end of the deploy that carried it.">
            To deploy
          </Th>
          <Th num>Lead time</Th>
          <Th num>Deployed</Th>
        </tr>
      </thead>
      <tbody>
        {rows.map((c) => (
          <tr key={`${c.repo}/${c.number}`}>
            <Td className="col-main">
              <span className="pf-name">
                <OutLink
                  className="dt-name row-link"
                  to={c.url}
                  tip={`Open on GitHub: ${c.repo} #${c.number}, ${c.title}`}
                >
                  {c.title}
                </OutLink>
                <span className="pf-sub clip">
                  {`#${c.number}${c.author ? ` by ${c.author}` : ''}${named ? `, ${c.repo}` : ''}`}
                </span>
              </span>
            </Td>
            <Td className="col-num mono" label="To merge">
              {span(c.mergeS)}
            </Td>
            <Td className="col-num mono" label="To deploy">
              {span(Math.max(0, c.leadS - c.mergeS))}
            </Td>
            <Td className="col-num mono" label="Lead time">
              {span(c.leadS)}
            </Td>
            <Td className="col-num" label="Deployed">
              <RelativeTime at={c.deployedAt} now={now} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const listNames: Record<DeliveryList, { title: string; none: string; why: string }> = {
  deploys: {
    title: 'Deploys',
    none: 'No deploy in this range',
    why: 'Deploys appear here once one finished inside the selected time range.',
  },
  changes: {
    title: 'Changes',
    none: 'No deployed change in this range',
    why: 'A change is listed once its pull request was merged and a deploy that ended well carried it.',
  },
  failures: {
    title: 'Failures',
    none: 'No deploy failed in this range',
    why: 'A deploy counts as failed when it ended with an error, was rolled back or carried a change that was reverted.',
  },
}

/** The rows the figures were counted from. */
export const Lists = ({
  data,
  route,
  csv,
  onList,
}: {
  data: Delivery
  route: DeliveryRoute
  csv: (list: DeliveryList) => string
  onList: (list: DeliveryList) => void
}) => {
  const list = route.list ?? 'deploys'
  const failed = useMemo(() => failuresOf(data.deploys), [data])
  const named = route.only === undefined
  const counts: Record<DeliveryList, number> = {
    deploys: data.now.finished,
    changes: data.now.changes,
    failures: data.now.failures,
  }
  const deploys = capped(list === 'failures' ? failed : data.deploys, ROWS)
  const changes = capped(data.changes, ROWS)
  const shown = list === 'changes' ? changes.rows.length : deploys.rows.length
  usePanelInView(LIST, list)
  return (
    <Cell
      id={LIST}
      title="Counted from"
      span="full"
      size="grow"
      info="The rows the figures above were counted from, the newest first."
      data={list === 'changes' ? data.changes : list === 'failures' ? failed : data.deploys}
      actions={
        <>
          <Segmented
            label="List"
            value={list}
            options={deliveryLists.map((l) => ({ value: l, label: `${listNames[l].title} ${counts[l]}` }))}
            onChange={onList}
          />
          {named ? null : <CsvLink to={csv(list)} part />}
        </>
      }
    >
      {shown === 0 ? (
        <NothingInRange title={listNames[list].none} why={listNames[list].why} />
      ) : (
        <div className="pf-slot">
          {list === 'changes' ? (
            <Changes rows={changes.rows} named={named} />
          ) : (
            <Deploys rows={deploys.rows} named={named} failures={list === 'failures'} />
          )}
          {counts[list] > shown ? (
            <p className="pf-note">
              {`The newest ${shown} of ${counts[list]}. ${named ? 'Choose a repository for a CSV of every one.' : 'The CSV holds every one, up to 200.'}`}
            </p>
          ) : null}
        </div>
      )}
    </Cell>
  )
}

const Loading = () => (
  <Cell id="delivery-deploys" title="Deploys by day" span="full" size="grow">
    <Skeleton lines={8} />
  </Cell>
)

/** What is missing from the figures, in plain sentences. */
export const linesOf = (data: Delivery, report: RepoDelivery | undefined): string[] => [
  report && report.definition && report.merged > data.now.changes
    ? `${plural(report.merged, 'pull request was', 'pull requests were')} merged in the range, and ${data.now.changes} of the changes deployed in it are listed; the others wait for a deploy or went to another branch.`
    : '',
  readsLine(data.reads),
  data.pullReads.unavailable > 0 && data.pullReads.reason !== data.reads.reason
    ? readsLine(data.pullReads)
    : '',
  report ? partialLine(report.partialBefore, at) : '',
]

const Body = ({
  route,
  delivery,
  named,
  onChoose,
}: {
  route: DeliveryRoute
  delivery: ReturnType<typeof useDelivery>
  named: Named
  onChoose: Choose
}) => {
  const { data, isLoading, isError, error, refetch, arg } = delivery
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isError && data === undefined)
    return (
      <div className="page-body">
        <Cell id="delivery-deploys" title="Deploys by day" span="full" size="fill">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      </div>
    )
  const report = route.only ? data?.repositories[0] : undefined
  const lines = data ? linesOf(data, report) : []
  const personal = route.only !== undefined && (route.deploy !== undefined || named[route.only] !== undefined)
  const kept = route.only !== undefined && named[route.only] !== undefined
  return (
    <div className="page-body">
      <Figures data={data} first={first} route={route} />
      {report ? (
        <DefinitionPanel report={report} personal={personal} kept={kept} lines={lines} onChoose={onChoose} />
      ) : null}
      {first || !data ? (
        <Loading />
      ) : (
        <>
          {data.measured > 0 ? <Charts data={data} /> : null}
          {route.only ? null : <Repositories data={data} route={route} lines={lines} onChoose={onChoose} />}
          {data.measured > 0 ? (
            <Lists
              data={data}
              route={route}
              csv={(list) => deliveryCsv(arg, list === 'changes' ? 'changes' : undefined)}
              onList={(list) => replacePlace(listHref(route, list))}
            />
          ) : null}
        </>
      )}
    </div>
  )
}

/** How often the repositories deploy, how long a change takes to get there, how often a deploy fails and how long it takes to recover, each with the rows it was counted from. */
export const DeliveryPage = ({ route }: { route: DeliveryRoute }) => {
  const { only, deploy, list } = route
  const { delivery, named, keep } = useKeptDelivery(only, deploy)
  const choose: Choose = (repo, text) => {
    keep(repo, text)
    go(href({ name: 'delivery', only: repo, ...(text ? { deploy: text } : {}), ...(list ? { list } : {}) }))
  }
  return (
    <Page
      title="Delivery"
      subtitle="How often changes reach their users, how long they take, and how often a deploy goes wrong."
      width="wide"
      actions={
        <>
          <RepoFilter
            only={only}
            known={delivery.data?.repositories.map((r) => r.repo) ?? []}
            onSelect={(repo) =>
              go(href({ name: 'delivery', ...(repo ? { only: repo } : {}), ...(list ? { list } : {}) }))
            }
          />
          {only ? null : <CsvLink to={deliveryCsv(delivery.arg)} />}
        </>
      }
    >
      <Body route={route} delivery={delivery} named={named} onChoose={choose} />
    </Page>
  )
}
