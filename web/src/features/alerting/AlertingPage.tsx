import { go } from '../../app/navigate'
import { href, type AlertingTab } from '../../app/route'
import { Cell, ErrorState, Page, Skeleton, Tabs, tabIds, useFirstLoad } from '../../ui'
import '../scope/fit.css'
import { useAlertingQuery } from './api'
import { RulesTab } from './RulesTab'
import { SinksTab } from './SinksTab'
import { ThresholdsTab } from './ThresholdsTab'
import './alerting.css'

const BASE = 'alerting'

const labels: Record<AlertingTab, string> = { rules: 'Rules', sinks: 'Sinks', thresholds: 'Thresholds' }

const order: AlertingTab[] = ['rules', 'sinks', 'thresholds']

/** What raises findings and where they go: detectors by category, sinks by kind and their thresholds. */
export const AlertingPage = ({ tab }: { tab: AlertingTab }) => {
  const { data, isLoading, isError, error, refetch } = useAlertingQuery()
  const first = useFirstLoad(isLoading, data !== undefined)
  const ids = tabIds(BASE, tab)
  return (
    <Page
      title="Alerting"
      subtitle="What turns a run into a finding, and where those findings are sent."
      width="wide"
      className="fit al-page"
    >
      <Tabs
        label="Alerting sections"
        base={BASE}
        value={tab}
        tabs={order.map((t) => ({
          value: t,
          label: labels[t],
          count: data
            ? t === 'rules'
              ? data.detectors.length + data.rules.length + data.external.length
              : t === 'sinks'
                ? data.sinks.length
                : undefined
            : undefined,
        }))}
        onChange={(t) => {
          go(href({ name: 'alerting', tab: t }))
        }}
      />
      <div className="fit-body" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        {isError && data === undefined ? (
          <Cell id="alerting-error" title={labels[tab]} body="list">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </Cell>
        ) : first || !data ? (
          <Cell id="alerting-loading" title={labels[tab]} body="list" data={[]}>
            <Skeleton lines={8} />
          </Cell>
        ) : tab === 'sinks' ? (
          <SinksTab view={data} />
        ) : tab === 'thresholds' ? (
          <ThresholdsTab view={data} />
        ) : (
          <RulesTab view={data} />
        )}
      </div>
    </Page>
  )
}
