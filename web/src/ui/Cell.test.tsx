import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Cell } from './Cell'
import kit from './kit.css?raw'
import parts from './parts.css?raw'
import tokens from './tokens.css?raw'

const html = (node: React.ReactNode): string => renderToStaticMarkup(node)

const rem = (name: string): number => {
  const m = new RegExp(`${name}:\\s*(\\d*\\.?\\d+)rem`).exec(tokens)
  if (!m) throw new Error(`${name} is not a rem token`)
  return Number(m[1])
}

const ruleOf = (selector: string): string => {
  const at = kit.indexOf(`\n${selector} {`)
  if (at === -1) throw new Error(`no rule for ${selector}`)
  return kit.slice(at, kit.indexOf('}', at))
}

describe('the head of a Cell', () => {
  it('underlines a link, never a box', () => {
    const links = kit.match(/\.cell-actions > :is\(a[^{,]*, \.route-link\)[^{,\s]*/g) ?? []
    expect(links.length).toBeGreaterThan(0)
    for (const link of links) expect(link).toContain(':is(a, .route-link):not(.btn)')
  })

  it('has its menu on the line of its title, also on a narrow page that gives it more room', () => {
    const head = '\\.cell-head:has\\(> \\.cell-meta\\)'
    const room = new RegExp(`${head} \\{\\s*padding-block: ([^;]+);`).exec(parts)?.[1]
    const menu = new RegExp(`${head} > \\.panel-menu \\{\\s*inset-block-start: ([^;]+);`).exec(kit)?.[1]
    expect(room).toBeDefined()
    expect(menu).toBe(room)
  })
})

describe('Cell size', () => {
  it('is bounded when nothing is said: the default size is the largest', () => {
    const out = html(<Cell title="Runs">x</Cell>)
    expect(out).toContain('data-panel-size="l"')
    expect(out).not.toContain('data-panel-reason')
  })

  it('writes each size and keeps the body inside the section', () => {
    for (const size of ['s', 'm', 'l', 'fill'] as const) {
      const out = html(
        <Cell title="Runs" size={size}>
          rows
        </Cell>,
      )
      expect(out).toContain(`data-panel-size="${size}"`)
      expect(out.indexOf('class="cell-body"')).toBeGreaterThan(out.indexOf('<header'))
      expect(out.indexOf('rows')).toBeGreaterThan(out.indexOf('class="cell-body"'))
    }
  })

  it('writes the reason of a flow panel next to its size', () => {
    const out = html(
      <Cell title="Runs" size="flow" reason="the page is this one table">
        rows
      </Cell>,
    )
    expect(out).toContain('data-panel-size="flow"')
    expect(out).toContain('data-panel-reason="the page is this one table"')
  })

  it('keeps the old props: span, scroll and the body kinds', () => {
    const out = html(
      <Cell title="Runs" span="full" scroll body="list">
        rows
      </Cell>,
    )
    expect(out).toContain('class="cell cell-full cell-scroll"')
    expect(out).toContain('class="cell-body cell-body-list"')
    expect(
      html(
        <Cell title="Trend" body="chart">
          x
        </Cell>,
      ),
    ).toContain('class="cell-body cell-body-chart"')
  })
})

describe('Cell see all', () => {
  it('puts the link in the head actions, outside the scrolling body', () => {
    const out = html(
      <Cell title="Runs" seeAll={{ to: '/runs', label: 'All runs' }}>
        rows
      </Cell>,
    )
    expect(out).toContain('href="/runs"')
    expect(out.indexOf('All runs')).toBeLessThan(out.indexOf('class="cell-body"'))
    expect(out.indexOf('class="cell-actions"')).toBeLessThan(out.indexOf('All runs'))
  })

  it('draws no actions area when there is nothing to put in it', () => {
    expect(html(<Cell title="Runs">rows</Cell>)).not.toContain('cell-actions')
  })

  it('keeps its foot under the body and inside the panel', () => {
    const out = html(
      <Cell title="Prices" foot={<div className="bar">Save</div>}>
        rows
      </Cell>,
    )
    expect(out).toMatch(/<div class="cell-body">rows<\/div><div class="bar">Save<\/div><\/section>$/)
  })
})

describe('panel sizes in the stylesheets', () => {
  it('orders the sizes and keeps each one at least as tall as the minimum body it must hold', () => {
    const [s, m, l] = [rem('--panel-max-s'), rem('--panel-max-m'), rem('--panel-max-l')]
    expect(s).toBeLessThan(m)
    expect(m).toBeLessThan(l)
    for (const min of ['--panel-tile', '--panel-list', '--panel-chart'])
      expect(s).toBeGreaterThanOrEqual(rem(min))
  })

  it('caps every body by default and scrolls it inside', () => {
    expect(ruleOf('.cell')).toContain('--panel-max: var(--panel-max-l)')
    const body = ruleOf('.cell-body')
    expect(body).toContain('max-block-size: var(--panel-max)')
    expect(body).toContain('overflow-y: auto')
  })

  it('keeps one inset on both sides, taking the room of the scrollbar from the end of a body that has it', () => {
    expect(ruleOf('.cell-body')).toContain(
      '--pad-end: max(0px, calc(var(--pad-card) - var(--scrollbar, 0px)))',
    )
    for (const size of ['flow', 'grow'])
      expect(ruleOf(`.cell[data-panel-size='${size}'] > .cell-body`)).toContain('--pad-end: var(--pad-card)')
    expect(kit).not.toContain('both-edges')
  })

  it('maps each size to its token and lifts the cap only for flow, grow and a maximised panel, and bounds fill by its page', () => {
    expect(ruleOf(".cell[data-panel-size='s']")).toContain('--panel-max: var(--panel-max-s)')
    expect(ruleOf(".cell[data-panel-size='m']")).toContain('--panel-max: var(--panel-max-m)')
    expect(ruleOf(".cell[data-panel-size='flow'] > .cell-body")).toContain('max-block-size: none')
    expect(ruleOf(".cell[data-panel-size='grow'] > .cell-body")).toContain('max-block-size: none')
    expect(parts).toMatch(/\.page \.cell\[data-large\] > \.cell-body \{[^}]*max-block-size: none/)
    expect(ruleOf(".cell[data-panel-size='fill']")).toContain('max-block-size: 100%')
    expect(kit.match(/max-block-size: none/g)).toHaveLength(2)
  })

  it('stretches a fill panel to the height left under the page head, never a fixed screen fraction', () => {
    const cell = ruleOf(".cell[data-panel-size='fill']")
    expect(cell).toContain('flex: 1 1 0')
    expect(cell).toContain('min-block-size: var(--panel-list)')
    expect(cell).not.toContain('100dvh')
    const body = ruleOf(".cell[data-panel-size='fill'] > .cell-body")
    expect(body).toContain('min-block-size: 0')
    expect(body).not.toContain('100dvh')
  })

  it('lets a grow panel end a page that scrolls with all of its content and no scroll of its own', () => {
    const body = ruleOf(".cell[data-panel-size='grow'] > .cell-body")
    expect(body).toContain('overflow-y: visible')
    expect(body).toContain('flex: 1 0 auto')
    expect(ruleOf(".cell[data-panel-size='grow']")).toContain('flex: 1 0 auto')
  })

  it('gives the panels of a frame what is left of the screen, above a floor, and whole panels their content', () => {
    expect(parts).toMatch(
      /\.page \.panel-frame:not\(\.is-whole\) \{\s*flex: 1 1 0;\s*min-block-size: var\(--panel-floor\);\s*grid-template-rows: minmax\(0, 1fr\);/,
    )
    expect(parts).toMatch(
      /\.page \.panel-frame \{\s*display: grid;\s*grid-template-rows: minmax\(min-content, 1fr\);/,
    )
  })

  it('reserves the scrollbar gutter of a scrolling body, so content never shifts sideways', () => {
    expect(ruleOf('.cell-body')).toContain('scrollbar-gutter: stable')
  })

  it('keeps the head outside the scroller, so it stays in view', () => {
    expect(ruleOf('.cell')).toContain('flex-direction: column')
    expect(ruleOf('.cell-head')).not.toContain('position: sticky')
  })
})
