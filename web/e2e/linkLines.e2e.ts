import { expect, test } from '@playwright/test'
import { open, seed } from './open'
import { REPO } from './pages'

const PLACES = ['/', '/repos', '/prs', '/runs', '/failures', `/r/${REPO}`]

/** The links whose line at rest is cut at its ends by the round corners of their own box. */
const cutLines = (): string[] =>
  [...document.querySelectorAll('a')]
    .filter((link) => {
      const style = getComputedStyle(link)
      return (
        link.getClientRects().length > 0 &&
        style.textDecorationLine.includes('underline') &&
        style.overflowX !== 'visible' &&
        Number.parseFloat(style.borderEndStartRadius) > 0
      )
    })
    .map((link) => link.textContent)

test('the line under a link is as long as its words', async ({ page }, info) => {
  test.skip(!['1280x720', '390x844'].includes(info.project.name), 'one desktop and one phone size are enough')
  await seed(page, 'dark')
  for (const place of PLACES) {
    await open(page, place)
    expect(await page.evaluate(cutLines), place).toEqual([])
  }
})
