import { expect, test, type Page } from '@playwright/test'
import { demoAnswer } from './demoAnswer'
import { at } from './open'
import { REPO, RUN } from './pages'

const ERROR = '6ca223b12faca12d'
const MANY = 3_000
const MOST_ROWS = 300
const MOST_NODES = 20_000

type Row = Record<string, unknown>
type Answer = Record<string, Row[]>

const answer = (page: Page, path: string, edit: (body: Answer) => unknown) =>
  demoAnswer(page, `${path}.json*`, edit)

/** Answers with one page after another of rows like the first one of the sample. */
const endless = async (page: Page, path: string, key: string) => {
  let n = 0
  await answer(page, path, (body) => ({
    ...body,
    total: MANY,
    next: 'more',
    [key]: Array.from({ length: 50 }, () => {
      n += 1
      const own = { id: n.toString(16).padStart(16, '0'), run_id: n, path: `e2e/${n}.spec.ts` }
      return { ...body[key]?.[0], ...own, ...(key === 'suites' ? { repo: `acme/service-${n}` } : {}) }
    }),
  }))
}

/** A run whose tests all failed with one error, each in a spec file of its own. */
const allFailed = (body: Answer): Answer => {
  const run = body['runs']?.[0] as Answer
  const like = run['tests']?.find((t) => t['outcome'] === 'failed')
  const tests = Array.from({ length: MANY }, (_, i) => ({ ...like, id: `t${i}`, spec: `e2e/${i}.spec.ts` }))
  const groups = [{ ...run['failure_groups']?.[0], count: MANY, tests: tests.map((t) => t.id) }]
  const specs = tests.map((t) => ({ ...run['specs']?.[0], path: t.spec }))
  return { ...body, runs: [{ ...run, tests, specs, failure_groups: groups }] }
}

const showAll = async (page: Page) => {
  const rows = page.locator('tbody tr')
  const more = page.getByRole('button', { name: /^Show \d+ more/ })
  await rows.first().waitFor()
  while (await more.count()) {
    const before = await rows.count()
    await more.last().click()
    await expect.poll(() => rows.count()).toBeGreaterThan(before)
  }
}

/** `list` is where the long list has its rows, for a page that shows others beside or under them. */
const isLight = async (page: Page, list = 'tbody tr') => {
  await expect(page.getByText(/^The first 300 (of [\d,]+ )?rows are shown/)).toBeVisible()
  expect(await page.locator(list).count()).toBeLessThanOrEqual(MOST_ROWS)
  expect(await page.evaluate(() => document.querySelectorAll('*').length)).toBeLessThan(MOST_NODES)
}

test.describe('a list of thousands of rows', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one desktop and one phone size are enough for a behaviour check',
    )
  })

  for (const [name, place, path, key] of [
    ['suites', '/tests?tab=suites', 'e2e/suites', 'suites'],
    ['runs', '/tests?tab=runs', 'e2e', 'runs'],
    ['files', '/tests?tab=specs', 'e2e/specs', 'specs'],
    ['tests', '/tests?tab=tests', 'e2e/tests', 'tests'],
    ['errors', '/tests?tab=errors', 'e2e/errors', 'errors'],
    [
      'tests of one error',
      `/tests?tab=errors&open=${REPO}/${ERROR}&var-repo=${REPO}`,
      `e2e/errors/${ERROR}`,
      'tests',
    ],
  ] as const) {
    test(`over time never fills the page: ${name}`, async ({ page }) => {
      await endless(page, path, key)
      await page.goto(at(place))
      await showAll(page)
      await isLight(page, name === 'tests of one error' ? '#e2e-error-tests tbody tr' : undefined)
    })
  }

  for (const view of ['causes', 'specs', 'tests']) {
    test(`of one run never fills the page: ${view}`, async ({ page }) => {
      await answer(page, 'run/e2e', allFailed)
      await page.goto(at(`/run/${RUN}?tab=tests&view=${view}`))
      await showAll(page)
      await isLight(page, view === 'specs' ? 'tr.e2e-row-spec' : undefined)
    })
  }
})
