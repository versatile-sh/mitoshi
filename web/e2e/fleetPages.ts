import type { Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import type { PageCase } from './pages'

type Coverage = { coverage: Record<string, unknown> }

const nothingRead = (page: Page) =>
  demoAnswer<Coverage & { groups: unknown[]; totals: unknown }>(page, 'findings.json', (body) => ({
    ...body,
    groups: [],
    totals: { findings: 0, groups: 0, saving_s: 0, saving_usd: 0 },
    coverage: { runs_considered: 0, runs_analysed: 0, runs_failed: 0, runs_unread: 88, pending: 0 },
  }))

const partlyRead = (page: Page) =>
  demoAnswer<Coverage>(page, 'findings.json', (body) => ({
    ...body,
    coverage: { ...body.coverage, runs_unread: 120, repos: [] },
  }))

/** The fleet pages of the menu in the states a person meets: narrowed, with a row open, partly read and with nothing read. */
export const fleetPages: PageCase[] = [
  { id: 'insights-new', hash: '#/insights?new=1' },
  {
    id: 'insights-one-repository',
    hash: '#/insights?severity=high',
    query: 'var-repo=versatile-sh/web-shop',
  },
  { id: 'insights-no-match', hash: '#/insights?severity=high&detector=SET001' },
  {
    id: 'insights-open-row',
    hash: '#/insights',
    prepare: async (page) => {
      await page.locator('.ins-toggle').first().click()
      await page.locator('.ins-rows').first().waitFor()
    },
  },
  { id: 'insights-partly-read', hash: '#/insights', mock: partlyRead },
  { id: 'insights-nothing-read', hash: '#/insights', mock: nothingRead },
]
