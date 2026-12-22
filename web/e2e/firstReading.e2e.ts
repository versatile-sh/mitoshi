import { expect, test, type Page } from '@playwright/test'
import { startGithubServer } from './githubServer'

const ONE = 'acme/api'
const TWO = 'acme/web'

const row = (page: Page, repo: string) => page.getByRole('row').filter({ hasText: repo })

test.beforeEach(({}, info) => {
  test.skip(
    !['1280x720', '390x844'].includes(info.project.name),
    'one desktop and one phone size are enough for a behaviour check',
  )
})

test.describe('the first opening', () => {
  test('says what is being read, then fills in by itself', async ({ page }) => {
    const github = await startGithubServer(page, { [ONE]: 'waiting', [TWO]: 'waiting' })
    const tile = (name: string) => page.getByRole('region', { name, exact: true })
    await page.goto('/#/')
    await expect(page.getByRole('status').getByText('Reading your repositories')).toBeVisible()
    await expect(tile('Workflow runs')).toHaveCount(0)
    github.repos.set(ONE, 'listed')
    await expect(tile('Workflow runs')).toContainText('3 completed')
    await expect(tile('Estimated cost')).toContainText('Reading the jobs…')
    await expect(tile('Median queue wait')).toContainText('Reading the jobs…')
    github.repos.set(ONE, 'read')
    github.repos.set(TWO, 'read')
    await expect(tile('Workflow runs')).toContainText('6 completed')
    await expect(tile('Estimated cost')).toContainText('0.15')
    await expect(tile('Median queue wait')).toContainText('12')
  })

  for (const [last, slowMs] of [
    ['the overview', { overview: 700, runs: 50 }],
    ['the lists of runs', { overview: 50, runs: 700 }],
  ] as const)
    test(`goes from the reading straight to the numbers, with no zero in between, when ${last} answers last`, async ({
      page,
    }) => {
      await page.addInitScript(() => {
        const seen = new Set<string>()
        Object.assign(window, { seen })
        new MutationObserver(() => {
          const text = document.querySelector('#tile-runs .stat-sub')?.textContent
          if (text) seen.add(text)
        }).observe(document, { childList: true, subtree: true, characterData: true })
      })
      const github = await startGithubServer(page, { [ONE]: 'waiting', [TWO]: 'waiting' })
      await page.goto('/#/')
      await expect(page.getByText('Reading 0 of 2')).toHaveCount(1)
      github.slowMs = slowMs
      github.repos.set(ONE, 'listed')
      await expect(page.locator('#tile-runs')).toContainText('3 completed')
      github.repos.set(TWO, 'read')
      await expect(page.locator('#tile-runs')).toContainText('6 completed')
      const seen = await page.evaluate(() => [...(window as unknown as { seen: Set<string> }).seen])
      expect(seen).toEqual(['3 completed · 0 active', '6 completed · 0 active'])
    })

  test('never calls a repository empty before it was read', async ({ page }) => {
    const github = await startGithubServer(page, { [ONE]: 'read', [TWO]: 'waiting' })
    await page.goto('/#/repos')
    await expect(row(page, TWO)).toContainText('Reading')
    await expect(row(page, TWO)).not.toContainText('No runs yet')
    await expect(row(page, ONE)).toContainText(`Change 1 of ${ONE}`)
    github.repos.set(TWO, 'read')
    await expect(row(page, TWO)).toContainText(`Change 1 of ${TWO}`)
  })

  test('names a repository GitHub refused, with the way to change it', async ({ page }) => {
    await startGithubServer(page, { [ONE]: 'read', 'acme/typo': 'refused' })
    await page.goto('/#/repos')
    await expect(page.getByText(/GitHub did not find acme\/typo/)).toBeVisible()
    await expect(row(page, 'acme/typo')).toContainText('Not read')
    await page.getByRole('link', { name: 'Change the followed repositories' }).click()
    await expect(page).toHaveURL(/#\/settings/)
  })

  test('takes the place of the page when GitHub refused every repository', async ({ page }) => {
    const github = await startGithubServer(page, { 'acme/typo': 'refused' })
    await page.goto('/#/')
    await expect(page.getByText('This repository was not read')).toBeVisible()
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect.poll(() => github.refreshed).toContainEqual(['acme/typo'])
  })
})

test.describe('a server that follows nothing', () => {
  test('follows a repository from the page itself', async ({ page }) => {
    const github = await startGithubServer(page, {})
    await page.goto('/#/repos')
    await page.getByRole('textbox', { name: 'Add by owner/repo' }).fill(ONE)
    await page.getByRole('button', { name: 'Follow', exact: true }).click()
    await expect.poll(() => github.added).toEqual([ONE])
    github.repos.set(ONE, 'read')
    await expect(row(page, ONE)).toContainText(`Change 1 of ${ONE}`)
  })
})

test.describe('the refresh button', () => {
  test('reads the repositories in view from GitHub, on every page that shows them', async ({ page }) => {
    const github = await startGithubServer(page, { [ONE]: 'read', [TWO]: 'read' })
    await page.goto('/#/')
    for (const hash of ['#/', '#/runs', '#/failures', '#/repos', '#/trends', '#/queue', '#/tests']) {
      await page.goto(`/${hash}`)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      github.refreshed.length = 0
      const refresh = page.getByRole('button', { name: 'Refresh from GitHub' })
      await expect(refresh).toHaveAttribute('aria-busy', 'false')
      await refresh.click()
      await expect.poll(() => github.refreshed, { message: hash }).toContainEqual([ONE, TWO])
    }
  })

  test('reads one repository from GitHub on its own pages', async ({ page }) => {
    const github = await startGithubServer(page, { [ONE]: 'read', [TWO]: 'read' })
    await page.goto(`/#/r/${TWO}/overview`)
    await page.getByRole('button', { name: 'Refresh from GitHub' }).click()
    await expect.poll(() => github.refreshed).toEqual([[TWO]])
  })

  test('moves nothing beside it while the reading goes on', async ({ page }, info) => {
    test.skip(info.project.name === '390x844', 'a phone shows no label beside the button')
    const github = await startGithubServer(page, { [ONE]: 'waiting', [TWO]: 'waiting' })
    await page.goto('/#/')
    const beside = page.getByRole('button', { name: /^Time range/ })
    await expect(page.getByText('Reading 0 of 2')).toBeVisible()
    const before = await beside.boundingBox()
    github.repos.set(ONE, 'read')
    github.repos.set(TWO, 'read')
    await expect(page.locator('.refresh-age')).toHaveText(/^Synced/)
    expect(await beside.boundingBox()).toEqual(before)
  })
})
