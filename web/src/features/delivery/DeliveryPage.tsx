import { replacePlace } from '../../app/address'
import { go } from '../../app/navigate'
import { deliveryLists, type DeliveryList, type PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { dateTime, plural } from '../../lib/format'
import { Cell, ErrorState, Page, Skeleton, Stat, StatGrid, useFirstLoad } from '../../ui'
import { CsvLink } from '../performance/CsvLink'
import { atPanel } from '../performance/panel'
import { ViewBody, ViewRows } from '../performance/ViewBody'
import { partialLine, readsLine } from '../performance/reads'
import { pendingOf, readings, type Delivery, type RepoDelivery } from './delivery'
import { deliveryCsv, type useDelivery } from './deliveryApi'
import { DeliveryCharts } from './DeliveryCharts'
import { DeliveryLists, LIST, listOf } from './DeliveryLists'
import type { Choose } from './DeployPicker'
import type { Named } from './named'
import { NoDeploys } from './NoDeploys'
import { useKeptDelivery } from './useKeptDelivery'
import '../performance/performance.css'
import './delivery.css'

type DeliveryRoute = Extract<PerformanceRoute, { name: 'delivery' }>

const listsOfOne = deliveryLists.filter((l) => l !== 'repositories')

const at = (iso: string): string => dateTime(Date.parse(iso))

type FiguresProps = { data: Delivery | undefined; route: DeliveryRoute }

/** How often, how fast and how well changes are deployed. */
export const Figures = ({ data, route }: FiguresProps) => {
  const r = data ? readings(data.now, data.before) : null
  const drill = (list: DeliveryList, label: string) => ({
    drill: { to: atPanel(href({ ...route, list }), LIST), label },
  })
  const value = (v: string | null | undefined): string => v ?? (data ? 'n/a' : '–')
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
        info="From the first commit of a merged pull request to the end of the deploy that carried it: half of the changes deployed in the range took this long or less."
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
        info="From the end of a failed deploy to the end of the next good one: half of them took this long or less. A failure nothing has followed yet has no time."
        value={value(r?.restore.value)}
        sub={r?.restore.sub ?? ''}
        {...(r?.restore.value ? drill('failures', 'List the failures') : {})}
      />
    </StatGrid>
  )
}

/** What is missing from the figures, in plain sentences. */
export const linesOf = (data: Delivery, report: RepoDelivery | undefined): string[] => [
  report?.definition && report.merged > data.now.changes
    ? `${plural(report.merged, 'pull request was', 'pull requests were')} merged in the range, and ${data.now.changes} of the changes deployed in it are listed; the others wait for a deploy or went to another branch.`
    : '',
  report || pendingOf(data) === 0 ? readsLine(data.reads) : '',
  data.pullReads.unavailable > 0 && data.pullReads.reason !== data.reads.reason
    ? readsLine(data.pullReads)
    : '',
  report ? partialLine(report.partialBefore, at) : '',
]

type BodyProps = {
  route: DeliveryRoute
  delivery: ReturnType<typeof useDelivery>
  named: Named
  onChoose: Choose
}

const Body = ({ route, delivery, named, onChoose }: BodyProps) => {
  const { data, isLoading, isError, error, refetch, arg } = delivery
  const first = useFirstLoad(isLoading, data !== undefined)
  if (!data || first)
    return (
      <ViewBody view="delivery">
        {isError && !data ? null : <Figures data={undefined} route={route} />}
        <Cell id="delivery-deploys" title="Deploys by day" size="fill">
          {isError && !data ? (
            <ErrorState error={error} repo={route.only} onRetry={() => void refetch()} />
          ) : (
            <Skeleton lines={8} />
          )}
        </Cell>
      </ViewBody>
    )
  const report = route.only ? data.repositories[0] : undefined
  const lines = linesOf(data, report)
  const kept = route.only !== undefined && named[route.only] !== undefined
  const chosen = kept || (route.only !== undefined && route.deploy !== undefined)
  if (data.measured === 0)
    return (
      <ViewBody view="delivery">
        <NoDeploys data={data} report={report} personal={chosen} lines={lines} onChoose={onChoose} />
      </ViewBody>
    )
  const list = listOf(route.list, route.only !== undefined)
  return (
    <ViewBody view="delivery">
      <Figures data={data} route={route} />
      <ViewRows className="delivery-frame">
        {(size) => (
          <>
            <DeliveryCharts data={data} size={size} />
            <DeliveryLists
              data={data}
              report={report}
              personal={{ chosen, kept }}
              list={list}
              offered={report ? listsOfOne : deliveryLists}
              size={size}
              lines={lines}
              csv={deliveryCsv(arg, list === 'changes' ? 'changes' : undefined)}
              onChoose={onChoose}
              onList={(next) => replacePlace(href({ ...route, list: next }))}
            />
          </>
        )}
      </ViewRows>
    </ViewBody>
  )
}

/** How often the repositories deploy, how long a change takes to get there, how often a deploy fails and how long it takes to recover, each with the rows it was counted from. */
export const DeliveryPage = ({ route }: { route: DeliveryRoute }) => {
  const { only, deploy } = route
  const { delivery, named, keep, keeps } = useKeptDelivery(only, deploy)
  const choose: Choose = (repo, text) => {
    keep(repo, text)
    if (only || !keeps) go(href({ name: 'delivery', only: repo, ...(text ? { deploy: text } : {}) }))
  }
  return (
    <Page
      title="Delivery"
      subtitle="How often changes reach their users, how long they take, and how often a deploy goes wrong."
      width="wide"
      actions={only ? null : <CsvLink to={deliveryCsv(delivery.arg)} />}
    >
      <Body route={route} delivery={delivery} named={named} onChoose={choose} />
    </Page>
  )
}
