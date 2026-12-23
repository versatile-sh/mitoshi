import { expect, test, type Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import { at } from './open'
import { choose, STACKS_RUN } from './pages'

const TESTS = `/run/${STACKS_RUN}?tab=tests`

const open = async (page: Page, place: string) => {
  await page.goto(at(place))
  await page.waitForLoadState('networkidle')
}

const SOURCE = 'Source of the tests'
const VIEW = 'View of the tests'

/** What is chosen in a switch, which is one button with the choice on it where its bar has no room. */
const chosen = async (page: Page, label: string) => {
  const host = page.locator('.segmented-host').filter({ has: page.locator(`[aria-label="${label}"]`) })
  await host.waitFor()
  return host.evaluate((el) =>
    (el.classList.contains('is-compact')
      ? el.querySelector('button')
      : el.querySelector('input:checked')?.closest('label')
    )?.textContent?.trim(),
  )
}

const rowOf = (page: Page, test: string) => page.locator('#e2e-view tbody tr', { hasText: test })

const packages = 400
const kept = 5000
const everyTest = 50_000

const bigTest = (i: number) => ({
  id: `t${i}`,
  spec: `example.com/shop/internal/area${i % packages}`,
  title_path: [`TestCase${i}`],
  project: '',
  outcome: i < 40 ? 'failed' : 'passed',
  duration_ms: i % 900,
  retries: 0,
  ...(i < 40 ? { failure: 'new' } : {}),
})

type Body = { runs: Record<string, unknown>[] }

const bigRun = (body: Body) => {
  const go = body.runs.find((r) => r.framework === 'go')
  return {
    ...body,
    runs: [
      {
        ...go,
        totals: { tests: everyTest, passed: everyTest - 40, failed: 40, flaky: 0, skipped: 0, not_run: null },
        tests: Array.from({ length: kept }, (_, i) => bigTest(i)),
        tests_cut: everyTest - kept,
        specs: Array.from({ length: packages }, (_, i) => ({
          path: `example.com/shop/internal/area${i}`,
          project: '',
          duration_ms: 1000 + i,
          totals: { tests: 125, passed: i < 40 ? 124 : 125, failed: i < 40 ? 1 : 0, flaky: 0, skipped: 0 },
        })),
        failure_groups: [
          {
            id: 'g',
            message: 'panic: connection refused',
            count: 40,
            tests: Array.from({ length: 40 }, (_, i) => `t${i}`),
          },
        ],
      },
    ],
  }
}

test.describe('the tests of any stack', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'one desktop size is enough for a behaviour check')
  })

  test('open on every stack together, and one alone speaks its own words', async ({ page }) => {
    await open(page, TESTS)
    await expect.poll(() => chosen(page, SOURCE)).toBe('All')
    await expect(page.getByRole('radiogroup', { name: VIEW })).toContainText('Groups')
    await expect(rowOf(page, 'TestRestoreAfterCrash')).toContainText('Go · cache')
    await expect(rowOf(page, 'counts a retried test once')).toContainText('Vitest')
    await expect(page.locator('#e2e-flaky')).toContainText('pytest and Vitest cannot tell')

    await choose(SOURCE, 'Go')(page)
    await choose(VIEW, 'Packages')(page)
    await expect(page.locator('#e2e-view thead')).toContainText('Package')
    await expect(page.locator('#e2e-view')).toContainText('internal/cache')
    await expect(page.locator('#e2e-view')).not.toContainText('Go ·')

    await choose(SOURCE, 'pytest')(page)
    await expect(page.locator('#e2e-flaky')).toContainText('Not available')
    await expect(page.locator('#e2e-flaky')).not.toContainText(/\b0\b/)
  })

  test('step through the failures of all of them, with the list of all beside them', async ({ page }) => {
    await open(page, TESTS)
    await page.getByRole('link', { name: 'TestRestoreAfterCrash' }).click()
    const group = page.getByRole('group', { name: 'Failures of this run' })
    await expect(group).toContainText('Failure 1 of 7')
    await page.keyboard.press('j')
    await expect(group).toContainText('Failure 2 of 7')
    await page.keyboard.press('j')
    await expect(group).toContainText('Failure 3 of 7')
    await expect(page.getByRole('heading', { name: 'matches the reference image' })).toBeVisible()
    await expect(page.locator('#e2e-view .is-open')).toContainText('matches the reference image')
    await expect(rowOf(page, 'TestRestoreAfterCrash')).toBeVisible()
    expect(await chosen(page, SOURCE)).toBe('All')
  })

  test('mark a quarantined failure without its red', async ({ page }) => {
    await open(page, `${TESTS}&tool=go&view=tests`)
    const row = page.getByRole('row', { name: /TestRetryBackoff/ })
    await expect(row).toContainText('Quarantined')
    await expect(row.locator('.tone-danger')).toHaveCount(0)
    await open(page, `${TESTS}&tool=pytest&view=tests`)
    await expect(page.getByRole('row', { name: /test_reads_a_cut_file/ })).toContainText('Quarantine ended')
  })

  test('keep the page of a run with 50,000 tests light, and ask the server for its list', async ({
    page,
  }) => {
    const asked: string[] = []
    await demoAnswer<Body>(page, 'run/e2e-stacks.json', bigRun)
    await page.route('**/demo/run/e2e/tests.json', async (route) => {
      asked.push(route.request().url())
      await route.fulfill({
        json: {
          tests: Array.from({ length: 300 }, (_, i) => ({ framework: 'go', ...bigTest(i) })),
          total: 50_000,
        },
      })
    })
    await open(page, TESTS)
    await expect(page.locator('#e2e-failed')).toContainText('40')
    await expect(page.locator('#e2e-passed')).toContainText('of 50,000 tests')
    expect(asked).toHaveLength(0)
    await choose(VIEW, 'Tests')(page)
    await expect(page.locator('#e2e-view')).toContainText('Show 100 more of 49,900')
    expect(asked).toHaveLength(1)
    const rows = page.locator('#e2e-view tbody tr')
    await expect(rows).toHaveCount(100)
    await page.getByRole('button', { name: /^Show 100 more/ }).click()
    await page.getByRole('button', { name: /^Show 100 more/ }).click()
    await expect(page.locator('#e2e-view')).toContainText('The first 300 of 50,000 rows are shown.')
    expect(await page.evaluate(() => document.querySelectorAll('*').length)).toBeLessThan(20_000)
    await choose(VIEW, 'Packages')(page)
    await expect(page.locator('#e2e-view')).toContainText('Show 100 more of 300')
    expect(await page.evaluate(() => document.querySelectorAll('*').length)).toBeLessThan(20_000)
  })
})
