import type { ReactNode } from 'react'
import { go } from '../../app/navigate'
import { href, type AlertingTab } from '../../app/route'
import { Cell, ErrorState, Page, PageBars, SectionTabs, Skeleton, tabIds } from '../../ui'
import { useAlertEffectQuery, useAlertingQuery, useRecentAlertsQuery } from './api'
import { LatelyTab } from './LatelyTab'
import { AddRule, RulesTab } from './RulesTab'
import { AddSink, SinksTab } from './SinksTab'
import type { AlertingView } from './types'
import { useDrawnOnce } from './useDrawnOnce'
import './alerting.css'

const BASE = 'alerting'

type Part = {
  value: AlertingTab
  label: string
  count?: (view: AlertingView) => number
  body: (props: { view: AlertingView }) => ReactNode
  /** What adds something to the list of the tab. */
  add?: (props: { view: AlertingView }) => ReactNode
}

const parts: Part[] = [
  {
    value: 'rules',
    label: 'Rules',
    count: (v) => v.detectors.length + v.rules.length + v.external.length,
    body: RulesTab,
    add: AddRule,
  },
  { value: 'sinks', label: 'Sinks', count: (v) => v.sinks.length, body: SinksTab, add: AddSink },
  { value: 'lately', label: 'Lately', body: LatelyTab },
]

/** What raises findings and where they go: rules and detectors, sinks, and what both did lately. */
export const AlertingPage = ({ tab }: { tab: AlertingTab }) => {
  const { data, isError, error, refetch } = useAlertingQuery()
  const effect = useAlertEffectQuery(undefined, { skip: tab === 'sinks' })
  const recent = useRecentAlertsQuery(undefined, { skip: tab === 'rules' })
  const drawn = useDrawnOnce(data !== undefined, !effect.isLoading && !recent.isLoading)
  const ids = tabIds(BASE, tab)
  const open = parts.find((p) => p.value === tab)
  const label = open?.label ?? ''
  return (
    <Page
      title="Alerting"
      subtitle="What turns a run into a finding, and where those findings are sent."
      width="wide"
    >
      <PageBars>
        <SectionTabs
          label="Alerting sections"
          base={BASE}
          value={tab}
          sections={parts.map((p) => ({
            value: p.value,
            label: p.label,
            count: data && p.count?.(data),
          }))}
          short
          tools={data && open?.add ? <open.add view={data} /> : null}
          onChange={(t) => go(href({ name: 'alerting', tab: t }))}
        />
      </PageBars>
      <div
        className={tab === 'lately' ? 'page-body' : 'page-body fill-host'}
        role="tabpanel"
        id={ids.panel}
        aria-labelledby={ids.tab}
      >
        {isError && data === undefined ? (
          <Cell id="alerting-error" size="fill" title={label}>
            <ErrorState error={error} onRetry={() => void refetch()} />
          </Cell>
        ) : !data || !drawn || !open ? (
          <Cell id="alerting-loading" size="fill" title={label} data={[]}>
            <Skeleton lines={8} />
          </Cell>
        ) : (
          <open.body view={data} />
        )}
      </div>
    </Page>
  )
}
