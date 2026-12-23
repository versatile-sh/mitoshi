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

  const zoomed = (scale: number, inside: number) =>
    `<div id="content" class="shell-content"><div style="transform:scale(${scale});transform-origin:0 0"><div class="box" style="inline-size:100px;block-size:40px;overflow:hidden"><div style="inline-size:${inside}px;block-size:20px"><b>it</b></div></div></div></div>`

  test('what fits a box of a zoomed surface is not reported as cut', async ({ page }) => {
    const result = await run(page, zoomed(1.5, 100))
    expect(result.violations.filter((v) => v.check === 'clipped-content')).toEqual([])
  })

  test('what sticks out of a box is reported also where the surface is small', async ({ page }) => {
    const result = await run(page, zoomed(0.5, 110))
    expect(result.violations.map((v) => v.check)).toContain('clipped-content')
  })

  test('screen-reader-only text is not reported as clipped', async ({ page }) => {
    const hidden =
      '<style>.visually-hidden{position:absolute;inline-size:1px;block-size:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}</style><ol style="display:flex"><li><span class="visually-hidden" style="display:block">Choose the owner of the repositories</span></li></ol>'
    const result = await run(page, `<div id="content" class="shell-content">${hidden}</div>`)
    expect(result.violations.filter((v) => v.check === 'clipped-text')).toEqual([])
  })

  test('a sheet that lies over the page has the window as its box, not the page', async ({ page }) => {
    const sheet = (position: string) =>
      `<div id="content" class="shell-content"><div class="run-panel" style="block-size:150px"><div style="position:${position};inset:0"><section class="drawer" style="block-size:400px"><p style="margin:0">opened</p></section></div></div></div>`
    const escapes = async (position: string) =>
      (await run(page, sheet(position))).violations.filter((v) => v.check === 'escapes-container')
    expect(await escapes('fixed')).toEqual([])
    expect(await escapes('relative')).not.toEqual([])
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

  test('a panel sized to the screen within its declared max is bounded', async ({ page }) => {
    const result = await run(
      page,
      panel('style="block-size:calc(100vh - 2rem)"', 'max-block-size:calc(100vh - 5rem)'),
    )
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

  test('a grow panel is as tall as its content', async ({ page }) => {
    const result = await run(page, panel('data-panel-size="grow"', 'max-block-size:none;overflow-y:visible'))
    expect(unbounded(result.violations)).toEqual([])
  })

  test('a panel of a narrow page is as tall as its content', async ({ page }) => {
    const inPage = (width: string) =>
      panel('data-panel-size="fill"', 'max-block-size:none;overflow-y:visible').replace(
        /<section.*<\/section>/,
        (section) => `<main class="page" style="inline-size:${width}">${section}</main>`,
      )
    const phone = await run(page, inPage('24rem'))
    expect(unbounded(phone.violations)).toEqual([])
    const desktop = await run(page, inPage('60rem'))
    expect(unbounded(desktop.violations)).toHaveLength(1)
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

  const gapCss = '<style>:root{--space-6:24px}.cell{display:block;border:1px solid #888}</style>'
  const gaps = (violations: { check: string }[]) => violations.filter((v) => v.check === 'bottom-gap')
  const stage = (panel: string) => `${gapCss}<div id="content" class="shell-content">${panel}</div>`

  test('a short last panel that stops above the bottom of the screen is reported', async ({ page }) => {
    const result = await run(page, stage('<section class="cell" style="block-size:60px">short</section>'))
    expect(gaps(result.violations)).toHaveLength(1)
  })

  test('a last panel that reaches the bottom, less the page padding, is not reported', async ({ page }) => {
    const result = await run(
      page,
      stage('<section class="cell" style="block-size:calc(100% - 24px)">fills</section>'),
    )
    expect(gaps(result.violations)).toEqual([])
  })

  test('a page that scrolls has no bottom gap to report', async ({ page }) => {
    const result = await run(page, stage(`<section class="cell" style="block-size:900px">tall</section>`))
    expect(gaps(result.violations)).toEqual([])
  })

  const doubles = (violations: { check: string }[]) => violations.filter((v) => v.check === 'double-scroll')
  const list =
    '<div style="block-size:300px;overflow-y:auto"><p style="margin:0;block-size:900px">rows</p></div>'
  const wideStage = (body: string) =>
    `${gapCss}<style>html{font-size:10px}</style><div id="content" class="shell-content">${body}</div>`

  test('a panel that scrolls on a page that scrolls is reported', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 720 })
    const result = await run(page, wideStage(`<section class="cell">${list}</section>${tall}`))
    expect(doubles(result.violations)).toHaveLength(1)
  })

  test('one scroll is not reported: a panel on a page that fits, or a page whose panels are whole', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 720 })
    const short = list.replace('300px', '120px')
    const fits = await run(page, wideStage(`<section class="cell">${short}</section>`))
    expect(doubles(fits.violations)).toEqual([])
    const whole = await run(page, wideStage(`<section class="cell">${tall}</section>`))
    expect(doubles(whole.violations)).toEqual([])
  })

  test('a phone may scroll a list inside a page that scrolls', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    const result = await run(page, wideStage(`<section class="cell">${list}</section>${tall}`))
    expect(doubles(result.violations)).toEqual([])
  })

  const grid = (columns: string, items: string, style = '') =>
    `<style>.cell{border:1px solid #888;display:block}</style><div id="content" class="shell-content"><div style="display:grid;grid-template-columns:${columns};gap:16px;${style}">${items}</div></div>`
  const cell = (style = '') =>
    `<section class="cell" style="${style}"><p style="margin:0">panel</p></section>`
  const bands = (violations: { check: string }[]) => violations.filter((v) => v.check === 'empty-band')
  const heights = (violations: { check: string }[]) =>
    violations.filter((v) => v.check === 'row-height-mismatch')

  test('a panel on its own row that leaves a band beside it is reported', async ({ page }) => {
    const result = await run(page, grid('1fr 1fr', `${cell('grid-column:1/-1')}${cell('grid-column:1')}`))
    expect(bands(result.violations)).toHaveLength(1)
  })

  test('panels that fill every row are not reported', async ({ page }) => {
    const filled = await run(page, grid('1fr 1fr', `${cell()}${cell()}${cell('grid-column:1/-1')}`))
    expect(bands(filled.violations)).toEqual([])
  })

  test('two panels that leave empty tracks of a grid are reported', async ({ page }) => {
    const result = await run(page, grid('repeat(3, 1fr)', `${cell()}${cell()}`))
    expect(bands(result.violations)).toHaveLength(1)
  })

  test('panels in one row of different heights are reported', async ({ page }) => {
    const result = await run(
      page,
      grid(
        '1fr 1fr',
        `${cell('align-self:start;block-size:80px')}${cell('align-self:start;block-size:160px')}`,
      ),
    )
    expect(heights(result.violations)).toHaveLength(1)
    const even = await run(page, grid('1fr 1fr', `${cell('block-size:80px')}${cell()}`))
    expect(heights(even.violations)).toEqual([])
  })

  test('a tall panel beside two stacked ones ends with them', async ({ page }) => {
    const beside = (last: string) =>
      grid('1fr 1fr', `${cell('grid-row:span 2')}${cell('block-size:80px')}${cell(last)}`)
    const together = await run(page, beside('block-size:120px'))
    expect(heights(together.violations)).toEqual([])
    const apart = await run(
      page,
      grid(
        '1fr 1fr',
        `${cell('grid-row:span 2;block-size:300px')}${cell('align-self:start;block-size:80px')}${cell('align-self:start;block-size:40px')}`,
      ),
    )
    expect(heights(apart.violations)).toHaveLength(1)
  })

  const head = (menu: string, line = '') =>
    `<div id="content" class="shell-content"><header class="page-head"><button>New issue</button>${menu}<p style="margin:0">Failed in the last run</p>${line}</header></div>`
  const menu = (items: string) =>
    `<div style="position:fixed;inset:0 auto auto 0;inline-size:200px">${items}</div>`
  const overlaps = (violations: { check: string }[]) => violations.filter((v) => v.check === 'row-overlap')

  test('an open menu covers the row it hangs from and is not an overlap', async ({ page }) => {
    const result = await run(
      page,
      head(menu('<p style="margin:0">On GitHub</p><p style="margin:0">Copy</p>')),
    )
    expect(overlaps(result.violations)).toEqual([])
  })

  test('lines that overlap in an open menu, or in the row under it, are reported', async ({ page }) => {
    const over = '<p style="margin:-1em 0 0">One over the other</p>'
    const inside = await run(page, head(menu(`<p style="margin:0">On GitHub</p>${over}`)))
    expect(overlaps(inside.violations)).toHaveLength(1)
    const under = await run(page, head(menu('<p style="margin:0">On GitHub</p>'), over))
    expect(overlaps(under.violations)).toHaveLength(1)
  })

  test('a readout under the link that covers its row is reported, one above it is not', async ({ page }) => {
    const row = (style: string) =>
      `<style>.row-link::after{content:"";position:absolute;inset:0}</style><ul id="content" class="shell-content"><li style="position:relative;display:flex;gap:1rem"><a class="row-link" href="/one" title="acme/web">acme/web</a><span data-tip="" style="${style}">12 runs</span></li></ul>`
    const covered = (violations: { check: string }[]) =>
      violations.filter((v) => v.check === 'covered-readout')
    expect(covered((await run(page, row(''))).violations)).toHaveLength(1)
    expect(covered((await run(page, row('position:relative;z-index:2'))).violations)).toEqual([])
  })

  test('the menu of a panel beside the second line of its head is reported, on the line of the title it is not', async ({
    page,
  }) => {
    const panel = (top: number) =>
      `<header class="cell-head" style="position:relative;block-size:60px"><h2 class="cell-title" style="margin:0;font-size:16px;line-height:20px">Rules</h2><span class="cell-meta">24 of 25 active</span><div class="panel-menu" style="position:absolute;inset-inline-end:0;inset-block-start:${top}px"><button type="button" style="block-size:20px">Menu</button></div></header>`
    const off = (violations: { check: string }[]) => violations.filter((v) => v.check === 'menu-off-title')
    expect(off((await run(page, panel(20))).violations)).toHaveLength(1)
    expect(off((await run(page, panel(0))).violations)).toEqual([])
  })
})
