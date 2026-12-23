import type { PerformanceRoute, TuningTab } from '../../app/performance'
import { href } from '../../app/route'
import { dateTime } from '../../lib/format'
import { Cell, ErrorState, LinkButton, Page, Tooltip } from '../../ui'
import { partialLine, readsLine, sampledLine } from '../performance/reads'
import { ViewBody, type PerformanceView } from '../performance/ViewBody'
import { NextView } from './NextView'
import { RunnersView } from './RunnersView'
import { StorageView } from './StorageView'
import { WasteView } from './WasteView'
import { WhatIfView } from './WhatIfView'
import type { TuningReport } from './report'
import { useTuning } from './tuningApi'
import '../performance/performance.css'
import './tuning.css'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

const views: Record<TuningTab, PerformanceView> = {
  next: 'tuning',
  'what-if': 'tuning',
  runners: 'runners',
  storage: 'storage',
  waste: 'waste',
}

const abouts: Record<TuningTab, string> = {
  next: 'Which change to a workflow gives the most, and where the time of the runners goes.',
  'what-if': 'What a change to one workflow would do to its time and its cost.',
  runners: 'The processor and the memory of each job, and the smallest runner that fits it.',
  storage: 'What is kept in caches and artifacts, and whether it pays.',
  waste: 'Machine time that gave nothing back.',
}

const at = (iso: string): string => dateTime(Date.parse(iso))

/** How much of the range the report was counted from, in plain sentences. */
export const evidenceOf = (data: TuningReport | undefined): string[] =>
  data ? [sampledLine(data.coverage), readsLine(data.reads), partialLine(data.partialBefore, at)] : []

const Report = ({ route }: { route: TuningRoute }) => {
  const tuning = useTuning(route.only, route.workflow)
  const { data, isError, error, refetch } = tuning
  const waste = route.tab === 'waste'
  if (isError && !data)
    return (
      <Cell
        id="tuning-error"
        title={waste ? 'Time that gave nothing back' : 'By waiting saved'}
        span="full"
        size="fill"
      >
        <ErrorState error={error} repo={route.only} onRetry={() => void refetch()} />
      </Cell>
    )
  const lines = evidenceOf(data)
  return waste ? (
    <WasteView route={route} tuning={tuning} lines={lines} />
  ) : (
    <NextView route={route} tuning={tuning} lines={lines} />
  )
}

/** The change to a workflow to make first and where the time goes, a model to try a change on, the runner that fits each job, the caches and artifacts, and the time that gave nothing back: one view each. */
export const TuningPage = ({ route }: { route: TuningRoute }) => {
  const tab = route.tab ?? 'next'
  return (
    <Page
      title="Performance"
      subtitle={abouts[tab]}
      width="wide"
      actions={
        tab === 'what-if' ? (
          <Tooltip title="Back to the changes" placement="below" align="end" whenCut>
            {(bind) => (
              <LinkButton {...bind} href={href({ name: 'tuning' })} icon="arrow-left">
                Back to the changes
              </LinkButton>
            )}
          </Tooltip>
        ) : null
      }
    >
      <ViewBody view={views[tab]}>
        {tab === 'what-if' ? (
          <WhatIfView route={route} />
        ) : tab === 'runners' ? (
          <RunnersView route={route} />
        ) : tab === 'storage' ? (
          <StorageView route={route} />
        ) : (
          <Report route={route} />
        )}
      </ViewBody>
    </Page>
  )
}
