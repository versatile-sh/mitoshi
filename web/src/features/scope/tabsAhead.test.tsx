import type { ReactNode } from 'react'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import type { Needed } from '../../api/ahead'
import { repoTabs, type RepoTab } from '../../app/route'
import type { AppStore } from '../../app/store'
import { askedIn, drawn, placeholder, readAhead, serveSamples, stopSamples } from '../../testing/samples'
import { FailuresTab } from '../failures/FailuresTab'
import { InsightsTab } from '../insights/InsightsTab'
import { LogsTab } from '../logs/LogsTab'
import { PrsTab } from '../prs/PrsTab'
import { RunsTab } from '../runs/RunsTab'
import { TrendsTab } from '../trends/TrendsTab'
import { WorkflowsTab } from '../workflows/WorkflowsTab'
import { OverviewTab } from './OverviewTab'
import { useTabsAhead } from './tabsAhead'

const asked = vi.hoisted(() => ({ needed: null as Needed | null }))

vi.mock('../../api/ahead', async (original) => ({
  ...(await original<typeof import('../../api/ahead')>()),
  useAhead: (needed: Needed) => {
    asked.needed = needed
    return () => {}
  },
}))
vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '?demo&q=level%3Aerror&var-workflow=ci',
}))
vi.mock('../../lib/media', () => ({ useMedia: () => true, useRoomForLists: () => true }))

const REPO = 'versatile-sh/vtc'

const tabs: Record<RepoTab, ReactNode> = {
  overview: <OverviewTab repo={REPO} />,
  runs: <RunsTab repo={REPO} />,
  workflows: <WorkflowsTab repo={REPO} />,
  prs: <PrsTab repo={REPO} />,
  failures: <FailuresTab />,
  insights: <InsightsTab />,
  trends: <TrendsTab repo={REPO} />,
  logs: <LogsTab />,
}

const Page = (): null => {
  useTabsAhead(REPO)
  return null
}

let store: AppStore

const needed: Needed = (state) => asked.needed?.(state) ?? []

beforeAll(async () => {
  serveSamples()
  drawn(<Page />, `#/r/${REPO}/overview`)
  store = await readAhead(needed, repoTabs)
}, 30_000)

afterAll(stopSamples)

describe('a tab of a repository', () => {
  for (const tab of repoTabs)
    it(`opens with its answer: ${tab}`, () => {
      const hash = `#/r/${REPO}/${tab}`
      expect(drawn(tabs[tab], hash)).toMatch(placeholder)
      expect(drawn(tabs[tab], hash, store)).not.toMatch(placeholder)
    })

  it('costs GitHub nothing before somebody is about to open it: only runs and failures are read', async () => {
    expect(askedIn(await readAhead(needed, [])).toSorted()).toEqual(['failures', 'fleet', 'repoRuns', 'runs'])
  }, 30_000)

  it('has the log lines of the failure that stands open', () => {
    expect(drawn(tabs.failures, `#/r/${REPO}/failures`, store)).toContain('aria-label="Log lines"')
  })
})
