import { expect, test, type Page } from '@playwright/test'
import { startGithubServer } from './githubServer'

const ONE = 'acme/notes'
const TWO = 'acme/web'

const says = (page: Page) => page.getByText('No workflow has run here yet')
const wider = (page: Page) => page.getByRole('button', { name: /^Show the last/ })

test.beforeEach(({}, info) => {
  test.skip(
    !['1280x720', '390x844'].includes(info.project.name),
    'one desktop and one phone size are enough for a behaviour check',
  )
})

test.describe('a repository in which no workflow ever ran', () => {
  test('says so once on each page of its runs, and offers no wider range there', async ({ page }) => {
    await startGithubServer(page, { [ONE]: 'idle' })
    for (const place of ['/', '/runs', `/r/${ONE}/overview`, `/r/${ONE}/runs`]) {
      await page.goto(place)
      await expect(says(page), place).toHaveCount(1)
      await expect(wider(page), place).toHaveCount(0)
    }
  })

  test('is told apart from one that has runs, only not in the time range', async ({ page }) => {
    await startGithubServer(page, { [ONE]: 'idle', [TWO]: 'read' })
    await page.goto(`/runs?var-repo=${encodeURIComponent(ONE)}`)
    await expect(says(page)).toHaveCount(1)
    await page.getByRole('button', { name: 'Clear the filters' }).click()
    await expect(says(page)).toHaveCount(0)
  })
})
