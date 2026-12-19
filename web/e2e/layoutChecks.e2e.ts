import { expect, test, type Page } from '@playwright/test'
import { layoutChecks } from './layoutChecks'

const run = async (page: Page, body: string) => {
  await page.setContent(
    `<style>html,body{margin:0;height:100%}#content{block-size:200px;overflow-x:hidden;overflow-y:auto;scrollbar-gutter:stable both-edges}</style>${body}`,
  )
  return page.evaluate(layoutChecks)
}

const tall = '<div style="block-size:600px;background:#ddd"><p style="margin:0">content</p></div>'

test.describe('layoutChecks', () => {
  test('a stable both-edges scrollbar gutter is not overflow', async ({ page }) => {
    const result = await run(page, `<div id="content" class="shell-content">${tall}</div>`)
    const checks = result.violations.map((v) => v.check)
    expect(checks.filter((c) => c === 'frame-hscroll' || c === 'clipped-content')).toEqual([])
  })

  test('content wider than the region is still reported', async ({ page }) => {
    const wide =
      '<div style="inline-size:4000px;block-size:40px;background:#ddd"><p style="margin:0">wide</p></div>'
    const result = await run(page, `<div id="content" class="shell-content">${wide}${tall}</div>`)
    expect(result.violations.map((v) => v.check)).toContain('frame-hscroll')
  })
})
