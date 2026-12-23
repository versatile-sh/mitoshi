import { expect, test } from '@playwright/test'
import { open, seed } from './open'
import { REPO } from './pages'

const PLACES = ['/', '/repos', '/prs', '/runs', `/r/${REPO}`, `/r/${REPO}/runs`, `/r/${REPO}/prs`]
const FINGER = 24

type Edge = { panel: string; start: number; end: number }

/** How far the first and the last thing of a row stand from the edges of their panel, for each table on screen. */
const edges = (): Edge[] =>
  [...document.querySelectorAll('.cell-body .dt')].flatMap((table) => {
    const panel = table.closest('.cell-body')
    const row = table.querySelector('tbody tr')
    if (!panel || !row) return []
    const cells = [...row.children].filter((cell) => cell.getBoundingClientRect().width > 1)
    if (cells.length === 0) return []
    const inner = cells.map((cell) => {
      const box = cell.getBoundingClientRect()
      const style = getComputedStyle(cell)
      return {
        left: box.left + Number.parseFloat(style.paddingInlineStart),
        right: box.right - Number.parseFloat(style.paddingInlineEnd),
      }
    })
    const frame = panel.getBoundingClientRect()
    return [
      {
        panel: panel.parentElement?.id ?? '',
        start: Math.round(Math.min(...inner.map((c) => c.left)) - frame.left),
        end: Math.round(frame.right - Math.max(...inner.map((c) => c.right))),
      },
    ]
  })

/** The links and buttons of one row that a finger cannot tell apart: smaller than `size`, and nearer to another one than that. */
const crowded = (size: number): string[] => {
  const name = (e: Element): string => (e.getAttribute('aria-label') ?? e.textContent ?? '').trim()
  return [...document.querySelectorAll('.cell-body tbody tr')].flatMap((row) => {
    const all = [...row.querySelectorAll('a, button')].flatMap((e) => {
      const box = e.getBoundingClientRect()
      return box.width > 1 && box.height > 1 ? [{ e, box }] : []
    })
    return all
      .filter(({ box }) => box.width < size || box.height < size)
      .flatMap(({ e, box }) => {
        const x = box.left + box.width / 2
        const y = box.top + box.height / 2
        const near = all.find(({ e: other, box: b }) => {
          if (other === e) return false
          const away = Math.hypot(Math.max(b.left - x, 0, x - b.right), Math.max(b.top - y, 0, y - b.bottom))
          const small = b.width < size || b.height < size
          const apart = Math.hypot(b.left + b.width / 2 - x, b.top + b.height / 2 - y)
          return away < size / 2 || (small && apart < size)
        })
        return near ? [`${name(e)} and ${name(near.e)}`] : []
      })
  })
}

test.beforeEach(async ({ page }, info) => {
  test.skip(
    !['1280x720', '1024x768', '390x844'].includes(info.project.name),
    'a wide row, a narrow one and a phone are enough',
  )
  await seed(page, 'dark')
})

for (const place of PLACES) {
  test(`the rows of ${place} keep one distance from both edges of their panel`, async ({ page }) => {
    await open(page, place)
    const found = await page.evaluate(edges)
    expect(found.filter((e) => Math.abs(e.start - e.end) > 1)).toEqual([])
  })

  test(`the links in a row of ${place} leave room for a finger`, async ({ page }) => {
    await open(page, place)
    expect(await page.evaluate(crowded, FINGER)).toEqual([])
  })
}
