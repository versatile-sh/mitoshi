import { expect, test, type Page, type TestInfo } from '@playwright/test'
import { at } from './open'
import { REPO } from './pages'

const PAGE = at(`/pr/${REPO}/709?tab=files`)
const FILES = 300
const LINES = 150
const LONG = 3_000
const MOST_NODES = 20_000

const added = (name: string, lines: number) => ({
  filename: `src/${name}.ts`,
  status: 'added',
  additions: lines,
  deletions: 0,
  changes: lines,
  patch: [
    `@@ -0,0 +1,${lines} @@`,
    ...Array.from({ length: lines }, (_, i) => `+export const at${i + 1} = "${name} line ${i + 1}"`),
  ].join('\n'),
})

const files = [
  added('a-long-one', LONG),
  ...Array.from({ length: FILES - 1 }, (_, i) => added(`part-${String(i + 2).padStart(3, '0')}`, LINES)),
]

const open = async (page: Page) => {
  await page.route('**/demo/pr/files-709.json', (route) =>
    route.fulfill({ json: { head_sha: '1a7e5d3c9b2f4081736ce5da4b90f812c3d7a6e5', truncated: true, files } }),
  )
  await page.goto(PAGE)
  await page.locator('.diff-row').first().waitFor()
}

const nodes = (page: Page) => page.evaluate(() => document.querySelectorAll('*').length)

/** What the reader scrolls: the diffs beside the tree on a wide screen, the page itself on a phone. */
const scroller = (page: Page, info: TestInfo) =>
  page.locator(info.project.name === '390x844' ? '.shell-content' : '.files-diffs')

const height = (page: Page, info: TestInfo) => scroller(page, info).evaluate((el) => el.scrollHeight)

const scrollTo = (page: Page, info: TestInfo, share: number) =>
  scroller(page, info).evaluate((el, at) => {
    el.scrollTo({ top: (el.scrollHeight - el.clientHeight) * at, behavior: 'instant' })
  }, share)

const reach = async (page: Page, text: string) => {
  const row = page.getByText(text, { exact: true })
  await row.scrollIntoViewIfNeeded()
  await expect(row).toBeInViewport()
}

test.describe('a huge pull request', () => {
  test.beforeEach(({}, info) => {
    test.skip(
      !['1280x720', '390x844'].includes(info.project.name),
      'one desktop and one phone size are enough for a behaviour check',
    )
  })

  test('keeps only the rows near the screen in the page, from the first file to the last', async ({
    page,
  }, info) => {
    await open(page)
    const before = await height(page, info)
    expect(await nodes(page)).toBeLessThan(MOST_NODES)
    for (const share of [0.25, 0.5, 0.75]) {
      await scrollTo(page, info, share)
      await expect(page.locator('.diff-row').first()).toBeAttached()
      expect(await nodes(page)).toBeLessThan(MOST_NODES)
    }
    await scrollTo(page, info, 1)
    await reach(page, `"part-${FILES} line ${LINES}"`)
    expect(await nodes(page)).toBeLessThan(MOST_NODES)
    expect(await height(page, info)).toBe(before)
  })

  test('opens a file of thousands of lines without putting them all in the page', async ({ page }) => {
    await open(page)
    await page.getByRole('button', { name: /a-long-one\.ts/ }).click()
    await expect(page.getByText('"a-long-one line 1"', { exact: true })).toBeVisible()
    expect(await nodes(page)).toBeLessThan(MOST_NODES)
    await page
      .locator('[data-file="src/a-long-one.ts"]')
      .evaluate((el) => el.scrollIntoView({ block: 'end', behavior: 'instant' }))
    await reach(page, `"a-long-one line ${LONG}"`)
    expect(await nodes(page)).toBeLessThan(MOST_NODES)
  })

  test('goes from the tree to a file far away', async ({ page }, info) => {
    test.skip(info.project.name === '390x844', 'a phone keeps the tree in a drawer')
    await open(page)
    await page.getByRole('treeitem', { name: new RegExp(`part-${FILES}\\.ts`) }).click()
    await expect(page.getByText(`"part-${FILES} line 1"`, { exact: true })).toBeInViewport()
  })
})

test('a pull request of a usual size keeps every line in the page, so the browser can find it', async ({
  page,
}, info) => {
  test.skip(info.project.name !== '1280x720', 'one size is enough for a behaviour check')
  await page.goto(PAGE)
  await page.locator('.diff-row').first().waitFor()
  await expect(page.locator('.diff-rest, .diff-gap')).toHaveCount(0)
})
