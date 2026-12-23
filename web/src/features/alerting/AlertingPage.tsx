import { go } from '../../app/navigate'
import { href, type AlertingTab } from '../../app/route'
import { Cell, ErrorState, Page, PageBars, Skeleton, Tabs, tabIds, useFirstLoad } from '../../ui'
import { useAlertingQuery } from './api'
import { LatelyTab } from './LatelyTab'
import { RulesTab } from './RulesTab'
import { SinksTab } from './SinksTab'
import './alerting.css'

const BASE = 'alerting'

const labels: Record<AlertingTab, string> = { rules: 'Rules', sinks: 'Sinks', lately: 'Lately' }

const order: AlertingTab[] = ['rules', 'sinks', 'lately']

/** What raises findings and where they go: rules and detectors, sinks, and what both did lately. */
export const AlertingPage = ({ tab }: { tab: AlertingTab }) => {
  const { data, isLoading, isError, error, refetch } = useAlertingQuery()
  const first = useFirstLoad(isLoading, data !== undefined)
  const ids = tabIds(BASE, tab)
  return (
    <Page
      title="Alerting"
      subtitle="What turns a run into a finding, and where those findings are sent."
      width="wide"
    >
      <PageBars>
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
      </PageBars>
      <div
        className={tab === 'sinks' ? 'page-body fill-host' : 'page-body'}
        role="tabpanel"
        id={ids.panel}
        aria-labelledby={ids.tab}
      >
        {isError && data === undefined ? (
          <Cell id="alerting-error" size="fill" title={labels[tab]}>
            <ErrorState error={error} onRetry={() => void refetch()} />
          </Cell>
        ) : first || !data ? (
          <Cell id="alerting-loading" size="fill" title={labels[tab]} data={[]}>
            <Skeleton lines={8} />
          </Cell>
        ) : tab === 'sinks' ? (
          <SinksTab view={data} />
        ) : tab === 'lately' ? (
          <LatelyTab view={data} />
        ) : (
          <RulesTab view={data} />
        )}
      </div>
    </Page>
  )
}
