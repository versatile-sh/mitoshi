import { useMemo } from 'react'
import { go } from '../../app/navigate'
import { tuningTabs, type PerformanceRoute, type TuningTab } from '../../app/performance'
import { href } from '../../app/route'
import { dateTime } from '../../lib/format'
import { Cell, ErrorState, Page, Picker, Tabs, tabIds, type PickerOption } from '../../ui'
import { partialLine, readsLine, sampledLine } from '../performance/reads'
import { RepoFilter } from '../performance/RepoFilter'
import { NextView } from './NextView'
import { RunnersView } from './RunnersView'
import { StorageView } from './StorageView'
import { WasteView } from './WasteView'
import { WhatIfView } from './WhatIfView'
import type { TuningReport } from './report'
import { useTuning, type TuningRead } from './tuningApi'
import '../performance/performance.css'
import './tuning.css'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

const BASE = 'tuning'

const labels: Record<TuningTab, string> = {
  next: 'Next changes',
  'what-if': 'What if',
  runners: 'Runner sizes',
  storage: 'Caches and storage',
  waste: 'Waste',
}

const at = (iso: string): string => dateTime(Date.parse(iso))

const WorkflowFilter = ({ route, tuning }: { route: TuningRoute; tuning: TuningRead }) => {
  const known = tuning.data?.workflows
  const options = useMemo<PickerOption[]>(
    () => [
      { value: '', text: 'All workflows' },
      ...(known ?? [])
        .filter((w) => w.repo === route.only)
        .map((w) => ({ value: w.workflow, text: w.workflow })),
    ],
    [known, route.only],
  )
  if (!route.only) return null
  return (
    <Picker
      label="Workflow filter"
      trigger={<span>{route.workflow ?? 'All workflows'}</span>}
      options={options}
      value={route.workflow ?? ''}
      searchable
      onSelect={(v) =>
        go(
          href({
            name: 'tuning',
            ...(route.tab ? { tab: route.tab } : {}),
            ...(route.only ? { only: route.only } : {}),
            ...(v ? { workflow: v } : {}),
          }),
        )
      }
    />
  )
}

/** How much of the range the report was counted from, in plain sentences. */
export const evidenceOf = (data: TuningReport | undefined): string[] =>
  data ? [sampledLine(data.coverage), readsLine(data.reads), partialLine(data.partialBefore, at)] : []

const Report = ({ route, tuning }: { route: TuningRoute; tuning: TuningRead }) => {
  const { data, isError, error, refetch } = tuning
  if (isError && !data)
    return (
      <Cell id="tuning-error" title={labels[route.tab ?? 'next']} span="full" size="fill">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  const lines = evidenceOf(data)
  return route.tab === 'waste' ? (
    <WasteView route={route} tuning={tuning} lines={lines} />
  ) : (
    <NextView route={route} tuning={tuning} lines={lines} />
  )
}

/** Where the time of the runners goes and the next change to make: a map with ranked changes, a model to try them on, the runner that fits each job, the caches and artifacts, and the time that bought nothing. */
export const TuningPage = ({ route }: { route: TuningRoute }) => {
  const tab = route.tab ?? 'next'
  const tuning = useTuning(route.only)
  const ids = tabIds(BASE, tab)
  const workflows =
    tab === 'next' || tab === 'waste' || tab === 'runners' || (tab === 'what-if' && route.workflow)
  return (
    <Page
      title="Tuning"
      subtitle="Where the time goes, and the next change to make."
      width="wide"
      actions={
        <>
          {workflows ? <WorkflowFilter route={route} tuning={tuning} /> : null}
          <RepoFilter
            only={route.only}
            known={tuning.data?.workflows.map((w) => w.repo) ?? []}
            onSelect={(repo) =>
              go(
                href({
                  name: 'tuning',
                  ...(route.tab ? { tab: route.tab } : {}),
                  ...(repo ? { only: repo } : {}),
                }),
              )
            }
          />
        </>
      }
    >
      <Tabs
        label="Tuning views"
        base={BASE}
        value={tab}
        tabs={tuningTabs.map((t) => ({ value: t, label: labels[t] }))}
        onChange={(t) =>
          go(
            href({
              name: 'tuning',
              ...(t === 'next' ? {} : { tab: t }),
              ...(route.only ? { only: route.only } : {}),
              ...(route.workflow && t !== 'storage' ? { workflow: route.workflow } : {}),
            }),
          )
        }
      />
      <div className="page-body" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        {tab === 'what-if' ? (
          <WhatIfView route={route} />
        ) : tab === 'runners' ? (
          <RunnersView route={route} />
        ) : tab === 'storage' ? (
          <StorageView route={route} />
        ) : (
          <Report route={route} tuning={tuning} />
        )}
      </div>
    </Page>
  )
}
