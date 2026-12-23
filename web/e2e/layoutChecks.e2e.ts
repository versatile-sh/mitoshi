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
    `<div id="content" class="shell-content"><div style="inline-size:200px;transform:scale(${scale});transform-origin:0 0"><div class="box" style="inline-size:100px;block-size:40px;overflow:hidden"><div style="inline-size:${inside}px;block-size:20px"><b>it</b></div></div></div></div>`

  test('what fits a box of a zoomed surface is not reported as cut', async ({ page }) => {
    const result = await run(page, zoomed(1.5, 100))
    expect(result.violations.filter((v) => v.check === 'clipped-content')).toEqual([])
  })

  test('what sticks out of a box is reported also where the surface is small', async ({ page }) => {
    const result = await run(page, zoomed(0.5, 110))
    expect(result.violations.map((v) => v.check)).toContain('clipped-content')
  })

  test('what stands beside the picture of a canvas is reached by moving it, like the rest of a scroller', async ({
    page,
  }) => {
    const beside = (surface: string) =>
      `<div id="content" class="shell-content"><div class="cell" style="position:relative;block-size:150px;overflow:hidden"><div class="${surface}" style="block-size:150px;overflow:hidden"><p style="margin:0;transform:translateX(-80px)">a node</p></div></div></div>`
    const escapes = async (surface: string) =>
      (await run(page, beside(surface))).violations.filter((v) => v.check === 'escapes-container')
    expect(await escapes('cv-stage')).toEqual([])
    expect(await escapes('pane')).not.toEqual([])
  })

  test('a line that leaves its cell is reported, one that a clamp takes away is not', async ({ page }) => {
    const cell = (style: string) =>
      `<div id="content" class="shell-content"><table style="table-layout:fixed;inline-size:90px"><tr><td style="padding:0;line-height:20px"><div style="block-size:40px;${style}"><span>one two three four five six seven eight nine ten</span></div></td></tr></table></div>`
    const escapes = async (style: string) =>
      (await run(page, cell(style))).violations.filter((v) => v.check === 'escapes-container')
    expect(await escapes('')).not.toEqual([])
    expect(
      await escapes('display:-webkit-box;overflow:hidden;-webkit-box-orient:vertical;-webkit-line-clamp:2'),
    ).toEqual([])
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

  test('a tall panel fills every row it stands beside, and no row below its end', async ({ page }) => {
    const beside = `${cell()}${cell('grid-row:span 2')}${cell()}`
    const filled = await run(page, grid('1fr 1fr', beside))
    expect(bands(filled.violations)).toEqual([])
    const under = await run(page, grid('1fr 1fr', `${beside}${cell()}`))
    expect(bands(under.violations)).toHaveLength(1)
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

  test('a readout under the link that covers its row is reported, one above it or behind a drawer is not', async ({
    page,
  }) => {
    const row = (style: string) =>
      `<style>.row-link::after{content:"";position:absolute;inset:0}</style><ul id="content" class="shell-content"><li style="position:relative;display:flex;gap:1rem"><a class="row-link" href="/one" title="acme/web">acme/web</a><span data-tip="" style="${style}">12 runs</span></li></ul>`
    const covered = (violations: { check: string }[]) =>
      violations.filter((v) => v.check === 'covered-readout')
    const drawer =
      '<div style="position:fixed;inset:0;z-index:9;background:white"><ul style="margin:0"><li style="position:relative;block-size:200px"><a class="row-link" href="/two">Start page</a></li></ul></div>'
    expect(covered((await run(page, row(''))).violations)).toHaveLength(1)
    expect(covered((await run(page, row('position:relative;z-index:2'))).violations)).toEqual([])
    expect(covered((await run(page, `${row('position:relative;z-index:2')}${drawer}`)).violations)).toEqual(
      [],
    )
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

  test('a table keeps the same space at both sides of its panel, also when its last column is hidden', async ({
    page,
  }) => {
    const table = (hidden: string, kept: number) =>
      `<section class="cell" style="inline-size:360px"><div class="cell-body"><table class="dt" style="inline-size:100%;border-collapse:collapse"><thead><tr><th style="padding:4px 8px 4px 16px;text-align:start">Workflow</th><th style="padding:4px ${kept}px 4px 8px">In use</th><th style="padding:4px 16px 4px 8px;display:${hidden}">Ended</th></tr></thead></table></div></section>`
    const uneven = (violations: { check: string }[]) => violations.filter((v) => v.check === 'uneven-sides')
    expect(uneven((await run(page, table('table-cell', 8))).violations)).toEqual([])
    expect(uneven((await run(page, table('none', 8))).violations)).toHaveLength(1)
    expect(uneven((await run(page, table('none', 16))).violations)).toEqual([])
  })

  test('what a row has no room for may go out of sight whole, once nobody can reach it any more', async ({
    page,
  }) => {
    const row = (rest: string) =>
      `<div style="display:flex;flex-wrap:wrap;row-gap:20px;inline-size:200px;max-block-size:20px;overflow:clip"><span style="flex:none;inline-size:150px;line-height:20px">Needs attention</span><span ${rest} tabindex="0" style="flex:none;inline-size:100px;line-height:20px">Sampler off</span></div>`
    const cut = (violations: { check: string }[]) => violations.filter((v) => v.check === 'clipped-content')
    expect(cut((await run(page, row(''))).violations)).toHaveLength(1)
    expect(cut((await run(page, row('inert'))).violations)).toEqual([])
  })

  test('a head that stays while its rows go by stands at the edge of its panel, or under another that stays', async ({
    page,
  }) => {
    const rows = '<tr><td style="block-size:30px">vtc</td></tr>'.repeat(20)
    const panel = (pad: number, top: number, over = '') =>
      `<section class="cell"><div class="cell-body" style="block-size:150px;overflow:auto;padding-block-start:${pad}px">${over}<table class="dt" style="inline-size:100%;border-spacing:0"><thead><tr><th style="position:sticky;inset-block-start:${top}px;block-size:30px;background:white">Name</th></tr></thead>${rows}</table></div></section>`
    const bar = '<div style="position:sticky;inset-block-start:0;block-size:30px;background:white">Tabs</div>'
    const off = (violations: { check: string }[]) => violations.filter((v) => v.check === 'stuck-head')
    expect(off((await run(page, panel(0, 0))).violations)).toEqual([])
    expect(off((await run(page, panel(16, -16))).violations)).toEqual([])
    expect(off((await run(page, panel(0, 30, bar))).violations)).toEqual([])
    expect(off((await run(page, panel(0, 0, bar))).violations)).toHaveLength(1)
    expect(off((await run(page, panel(0, -16))).violations)).toHaveLength(1)
    expect(off((await run(page, panel(16, 0))).violations)).toHaveLength(1)
  })

  test('a button in the space that the link of its row keeps for it is not reported, one over its words is', async ({
    page,
  }) => {
    const row = (kept: number) =>
      `<ul style="margin:0;padding:0;inline-size:240px"><li style="position:relative;list-style:none"><a href="/run" style="display:block;padding-inline-end:${kept}px;line-height:30px">Charts that move with the data</a><button type="button" style="position:absolute;inset-block-start:0;inset-inline-end:0;inline-size:30px;block-size:30px">x</button></li></ul>`
    const over = (violations: { check: string }[]) => violations.filter((v) => v.check === 'row-overlap')
    expect(over((await run(page, row(32))).violations)).toEqual([])
    expect(over((await run(page, row(0))).violations)).toHaveLength(1)
  })

  const cut = (violations: { check: string }[]) => violations.filter((v) => v.check === 'cut-with-room')
  const clip = 'overflow:hidden;text-overflow:ellipsis;white-space:nowrap'

  test('a text that is cut while its row is empty beside it is reported, one that has no more room is not', async ({
    page,
  }) => {
    const row = (width: number, more = '') =>
      `<ul style="margin:0;padding:0;inline-size:600px"><li style="display:flex;justify-content:space-between"><span style="inline-size:${width}px;${clip}">portability (windows-latest, windows, 4, 1) on the default branch of this repository, again</span><span>2h</span></li>${more}</ul>`
    expect(cut((await run(page, row(300))).violations)).toHaveLength(1)
    expect(cut((await run(page, row(560))).violations)).toEqual([])
  })

  test('a word that stands in a bar of a chart keeps to its bar and is not reported', async ({ page }) => {
    const row = (position: string) =>
      `<ul style="margin:0;padding:0"><li style="position:relative;list-style:none;inline-size:600px;block-size:30px"><span style="display:block;position:${position};inset-inline-start:0;inline-size:90px;${clip}">Run the browser tests</span></li></ul>`
    expect(cut((await run(page, row('absolute'))).violations)).toEqual([])
    expect(cut((await run(page, row('static'))).violations)).toHaveLength(1)
  })

  test('a text that ends where the next column begins in another row of the list is not reported', async ({
    page,
  }) => {
    const row = (time: string) =>
      `<li style="display:grid;grid-template-columns:300px 1fr;list-style:none"><span style="${clip}">portability (windows-latest, windows, 4, 1) on the default branch of this repository, again</span><span style="text-align:end">${time}</span></li>`
    const list = (rows: string) => `<ul style="margin:0;padding:0;inline-size:600px">${rows}</ul>`
    const long = 'waits for a runner of the group large since 14:05, 12 before it'
    expect(cut((await run(page, list(row('2h') + row('3h')))).violations)).not.toEqual([])
    expect(cut((await run(page, list(row('2h') + row(long)))).violations)).toEqual([])
  })

  test('a column that is cut while the others of its table are empty is reported', async ({ page }) => {
    const table = (first: number) =>
      `<table style="table-layout:fixed;inline-size:600px;border-spacing:0"><colgroup><col style="inline-size:${first}px"><col></colgroup><tr><td style="${clip}">fix/674-playwright-jest-batch-and-the-second-branch-of-it-with-a-long-name-again-and-again</td><td>2h</td></tr></table>`
    expect(cut((await run(page, table(200))).violations)).toHaveLength(1)
    expect(cut((await run(page, table(560))).violations)).toEqual([])
  })

  test('a row that folds into lines is measured line by line', async ({ page }) => {
    const table = (width: number) =>
      `<table style="inline-size:360px;border-spacing:0"><tr style="display:grid"><td>50 runs</td><td style="display:flex;gap:8px"><span style="inline-size:${width}px;${clip}">fix/674-playwright-jest-batch-and-the-second-branch-of-it</span><span>1 h ago</span></td><td>main</td></tr></table>`
    expect(cut((await run(page, table(290))).violations)).toEqual([])
    expect(cut((await run(page, table(200))).violations)).toHaveLength(1)
  })

  test('a column that a bar fills is not empty', async ({ page }) => {
    const table = (bar: string) =>
      `<table style="table-layout:fixed;inline-size:600px;border-spacing:0"><colgroup><col style="inline-size:200px"><col></colgroup><tr><td style="${clip}">fix/674-playwright-jest-batch-and-the-second-branch-of-it-with-a-long-name-again-and-again</td><td><span ${bar} style="display:block;block-size:8px"></span></td></tr></table>`
    expect(cut((await run(page, table('role="img" aria-label="3 of 4 passed"'))).violations)).toEqual([])
    expect(cut((await run(page, table(''))).violations)).toHaveLength(1)
  })
})
