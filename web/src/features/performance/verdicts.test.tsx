import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { QueueReport, RunSummary } from '../../model/types'
import { CostOverTime } from '../cost/CostOverTime'
import { Figures as CostFigures, NoCompletedRuns } from '../cost/CostPage'
import { CostTable } from '../cost/CostTable'
import { LostPanel } from '../cost/LostPanel'
import { readCostWindow } from '../cost/window'
import { readDelivery } from '../delivery/delivery'
import { DeliveryLists } from '../delivery/DeliveryLists'
import { NoDeploys } from '../delivery/NoDeploys'
import { Figures as FailureFigures } from '../failures/FleetFailuresPage'
import { IdleScope } from '../fleet/firstRead'
import { Figures as InsightFigures, SavingsBars } from '../insights/FleetInsightsPage'
import { noCoverage } from '../insights/types'
import { HoursPanel } from '../queue/HoursPanel'
import { LabelPanel } from '../queue/LabelPanel'
import { readQueuePlan } from '../queue/plan'
import { WaitsPanel } from '../queue/WaitsPanel'
import { Figures as RepoFigures } from '../repos/ReposPage'
import { readFleetTrends } from '../trends/fleet'
import { Reliability } from '../trends/Reliability'
import { WhatChanged } from '../trends/WhatChanged'
import { Suggestions } from '../tuning/NextView'
import { readTuning } from '../tuning/report'
import { readStorage } from '../tuning/storage'
import { PaysPanel, StorageChanges } from '../tuning/StorageView'
import type { TuningRead } from '../tuning/tuningApi'
import { WasteView } from '../tuning/WasteView'
import { NothingFound } from './NothingFound'
import { readSampled, seenJobs, verdict } from './reads'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const texts = (node: ReactNode): string =>
  renderToStaticMarkup(<Provider store={createStore()}>{node}</Provider>)
    .replaceAll(/<[^>]+>/g, ' ')
    .replaceAll(/\s+/g, ' ')

const covered = (seen: boolean) => ({ runs_considered: 12, runs_analysed: seen ? 12 : 0 })

const tuned = (seen: boolean): TuningRead => ({
  data: readTuning({ coverage: covered(seen) }),
  isLoading: false,
  arg: { org: 'o', since: '7d' },
})

const pushed: RunSummary = {
  provider: 'github',
  repo: 'o/a',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  event: 'push',
  branch: 'main',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-20T12:00:00Z',
  duration_s: 60,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
}

const inPull: RunSummary = { ...pushed, event: 'pull_request', branch: 'fix/one' }

const flows = (success: number) => ({
  totals: { now: { runs: success } },
  workflows: [{ repo: 'o/a', workflow: 'ci', now: { runs: success, success } }],
})

const kept = { count: 1, size_bytes: 1 }

const changes = (answer: object): string => texts(<StorageChanges data={readStorage(answer)} size="fill" />)

const ofInsights = (seen: boolean) => ({ ...noCoverage, runs_analysed: seen ? 12 : 0, compared: 3 })

const costing = (seen: boolean) => readCostWindow({ runs: 12, days: ['2026-12-20'], coverage: covered(seen) })

const waited = (seen: boolean): QueueReport => ({
  labels: [],
  repos: [],
  saturation: { since: '', until: '', bucket_s: 60, series: [], runners_online: null },
  skipped: { unstarted: 0, invalid: 0 },
  runners: { read: 0, unavailable: 0 },
  reads: { repositories: 1, read: 1, pending: 0, unavailable: 0, skipped: 0 },
  coverage: { ...covered(seen), runs_failed: seen ? 0 : 12, truncated: false },
})

const deployed = (seen: boolean) =>
  readDelivery({
    measured: seen ? 1 : 0,
    repositories: [
      {
        repo: 'o/a',
        definition: { kind: 'environment', name: 'production' },
        deployments_unread: !seen,
      },
    ],
  })

const verdicts: { says: string; about: (seen: boolean) => ReactNode }[] = [
  {
    says: 'No change is worth making here',
    about: (seen) => (
      <Suggestions tuning={tuned(seen)} first={false} route={{ name: 'tuning' }} size="fill" />
    ),
  },
  {
    says: 'No machine time was lost',
    about: (seen) => <WasteView route={{ name: 'tuning', tab: 'waste' }} tuning={tuned(seen)} lines={[]} />,
  },
  {
    says: 'No storage is worth freeing',
    about: (seen) => (
      <StorageChanges data={readStorage(seen ? { caches: kept, artifacts: kept } : {})} size="fill" />
    ),
  },
  {
    says: 'No job restores a cache',
    about: (seen) => <PaysPanel data={readStorage({ coverage: covered(seen) })} size="fill" />,
  },
  {
    says: 'No workflow got slower or faster',
    about: (seen) => (
      <WhatChanged
        data={readFleetTrends(flows(seen ? 30 : 3))}
        first={false}
        stale={false}
        asked="since"
        scope={{ repo: false, workflow: false }}
        size="fill"
        csv=""
        onList={vi.fn()}
      />
    ),
  },
  {
    says: 'The default branch was never red',
    about: (seen) => <Reliability runs={[seen ? pushed : inPull]} />,
  },
  {
    says: 'Every default branch is green',
    about: (seen) => <FailureFigures runs={[seen ? pushed : inPull]} rows={[]} loading={false} />,
  },
  {
    says: 'No run passed or failed',
    about: (seen) => <FailureFigures runs={[]} rows={[]} loading={!seen} />,
  },
  {
    says: 'No result on a default branch',
    about: (seen) => <FailureFigures runs={[]} rows={[]} loading={!seen} />,
  },
  {
    says: 'No finished run to judge',
    about: (seen) => <RepoFigures cards={[]} loading={!seen} />,
  },
  {
    says: 'Nothing failed lately',
    about: (seen) => <RepoFigures cards={[]} loading={!seen} />,
  },
  {
    says: 'No main workflow got slower',
    about: (seen) => <RepoFigures cards={[]} loading={!seen} />,
  },
  {
    says: 'None new since last week',
    about: (seen) => (
      <InsightFigures
        insights={[]}
        bars={[]}
        groups={[]}
        coverage={ofInsights(seen)}
        followed={3}
        loading={false}
      />
    ),
  },
  {
    says: 'No time to win back',
    about: (seen) => (
      <SavingsBars
        id="insights-by-repository"
        title="Savings by repository"
        info=""
        rows={[]}
        noun="repository"
        picked={[]}
        loading={false}
        coverage={ofInsights(seen)}
        size="fill"
        labelOf={String}
      />
    ),
  },
  {
    says: '$ 0.00',
    about: (seen) => <CostFigures data={costing(seen)} month={undefined} />,
  },
  {
    says: 'None in this range',
    about: (seen) => <LostPanel data={costing(seen)} first={false} size="fill" />,
  },
  {
    says: 'No cost in this range',
    about: (seen) => (
      <CostOverTime
        data={costing(seen)}
        month={undefined}
        first={false}
        by="repositories"
        chart="days"
        size="fill"
      />
    ),
  },
  {
    says: 'No cost in this range',
    about: (seen) => (
      <CostTable
        data={costing(seen)}
        month={undefined}
        first={false}
        firstMonth={false}
        list="jobs"
        size="fill"
        edit={{ allowed: false, open: vi.fn() }}
      />
    ),
  },
  {
    says: 'No started job in this range',
    about: (seen) => (
      <WaitsPanel
        report={waited(seen)}
        waits={[]}
        target={60}
        hrefOf={String}
        by="label"
        loading={false}
        stale={false}
      />
    ),
  },
  {
    says: 'No started job in this range',
    about: (seen) => (
      <LabelPanel
        wait={undefined}
        report={waited(seen)}
        loading={false}
        plan={undefined}
        planError={undefined}
        onRetry={vi.fn()}
        target={60}
        onTarget={vi.fn()}
      />
    ),
  },
  {
    says: 'No started job in this range',
    about: (seen) => (
      <HoursPanel
        plan={readQueuePlan({ coverage: covered(seen) })}
        error={undefined}
        onRetry={vi.fn()}
        stale={false}
      />
    ),
  },
  {
    says: 'No deploy failed in this range',
    about: (seen) => (
      <DeliveryLists
        data={deployed(seen)}
        report={undefined}
        personal={{ chosen: false, kept: false }}
        list="failures"
        offered={['failures']}
        size="fill"
        lines={[]}
        csv=""
        onChoose={vi.fn()}
        onList={vi.fn()}
      />
    ),
  },
  {
    says: 'No deploy in this range',
    about: (seen) => (
      <NoDeploys
        data={deployed(seen)}
        report={deployed(seen).repositories[0]}
        personal={false}
        lines={[]}
        onChoose={vi.fn()}
      />
    ),
  },
]

describe('a panel that has nothing to report', () => {
  it.each(verdicts)('says "$says" only of what was read', ({ says, about }) => {
    expect(texts(about(true))).toContain(says)
    expect(texts(about(false))).not.toContain(says)
  })

  it('names what is missing behind its verdict', () => {
    const half = readSampled({ runs_considered: 9, runs_analysed: 5, runs_failed: 4 })
    expect(verdict('No change', 'A change saves time.', seenJobs(half, 'One was left out.'))).toEqual({
      title: 'No change',
      why: 'A change saves time. The jobs of 5 of 9 runs were read, 4 could not be read. The others count like the read runs of their workflow. One was left out.',
    })
  })

  it('tells a range without a run from runs that nobody could read', () => {
    expect(seenJobs(readSampled({}))).toMatchObject({ count: 0, unknown: 'No finished run in this range' })
    expect(seenJobs(readSampled(covered(false)))).toEqual({
      count: 0,
      unknown: 'Nothing to say before the jobs are read',
      missing: 'None of the 12 runs was read yet.',
      unread: true,
    })
  })
})

describe('a page about repositories in which no workflow ever ran', () => {
  const pages: { name: string; page: ReactNode }[] = [
    {
      name: 'a verdict',
      page: <NothingFound title="No change" why="None saves time." seen={seenJobs(readSampled({}))} />,
    },
    { name: 'the cost', page: <NoCompletedRuns /> },
    {
      name: 'the delivery',
      page: (
        <NoDeploys
          data={readDelivery({ repositories: [] })}
          report={undefined}
          personal={false}
          lines={[]}
          onChoose={vi.fn()}
        />
      ),
    },
  ]

  it.each(pages)('says so, and nothing of its time range: $name', ({ page }) => {
    expect(texts(page)).not.toContain('No workflow has run here yet')
    const idle = texts(<IdleScope value={['o/a']}>{page}</IdleScope>)
    expect(idle).toContain('GitHub has no run of o/a.')
    expect(idle).not.toContain('range')
  })
})

describe('a list of changes for runs that no workflow file describes', () => {
  const views: { name: string; view: ReactNode }[] = [
    {
      name: 'What to change',
      view: (
        <Suggestions
          tuning={tuned(true)}
          first={false}
          route={{ name: 'tuning', workflow: 'Dependabot' }}
          size="fill"
        />
      ),
    },
    {
      name: 'Waste',
      view: (
        <WasteView
          route={{ name: 'tuning', tab: 'waste', workflow: 'Dependabot' }}
          tuning={tuned(true)}
          lines={[]}
        />
      ),
    },
  ]

  it.each(views)('says why it is empty and passes no verdict: $name', ({ view }) => {
    const said = texts(view)
    expect(said).toContain('Nothing to change for Dependabot')
    expect(said).not.toContain('No change is worth making here')
    expect(said).not.toContain('No machine time was lost')
  })
})

describe('the changes that free storage', () => {
  it('say of which half nothing is known', () => {
    const artifacts = changes({ artifacts: kept, caches_reason: 'The token may not read the caches.' })
    expect(artifacts).toContain('Nothing to free among the artifacts')
    expect(artifacts).toContain('The caches could not be read, so nothing is said of them.')
    expect(changes({ caches: kept })).toContain('Nothing to free among the caches')
    expect(changes({})).toContain('Nothing to say before the caches and the artifacts are read')
  })
})
