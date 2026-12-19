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
  const panelCss =
    '<style>:root{--panel-max-l:32rem}.cell{--panel-max:var(--panel-max-l);display:flex;flex-direction:column;border:1px solid #888}.cell-head{block-size:3rem}.cell-body{flex:1;max-block-size:var(--panel-max);overflow-y:auto}</style>'
  const rows = '<div style="block-size:3000px"><p style="margin:0">rows</p></div>'
  const panel = (attrs: string, bodyStyle = '') =>
    `${panelCss}<div id="content" class="shell-content"><section class="cell" ${attrs}><header class="cell-head">Title</header><div class="cell-body" style="${bodyStyle}">${rows}</div></section></div>`
  const unbounded = (violations: { check: string }[]) =>
    violations.filter((v) => v.check === 'unbounded-panel')

  test('a panel whose body is capped and scrolls is bounded', async ({ page }) => {
    const result = await run(page, panel('data-panel-size="l"'))
    expect(unbounded(result.violations)).toEqual([])
  })

  test('a panel with no max-block-size is reported', async ({ page }) => {
    const result = await run(page, panel('data-panel-size="l"', 'max-block-size:none'))
    expect(unbounded(result.violations)).toHaveLength(1)
  })

  test('a panel stretched far past its capped body is reported', async ({ page }) => {
    const result = await run(
      page,
      panel('data-panel-size="l" style="block-size:1500px"', 'max-block-size:var(--panel-max)'),
    )
    expect(unbounded(result.violations)).toHaveLength(1)
  })

  test('a flow panel needs a reason', async ({ page }) => {
    const bare = await run(page, panel('data-panel-size="flow"', 'max-block-size:none'))
    expect(unbounded(bare.violations)).toHaveLength(1)
    const said = await run(
      page,
      panel('data-panel-size="flow" data-panel-reason="the page is this one table"', 'max-block-size:none'),
    )
    expect(unbounded(said.violations)).toEqual([])
  })
})
