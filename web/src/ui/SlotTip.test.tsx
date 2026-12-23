import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { slotAt, SlotTip } from './SlotTip'
import { Sparkline } from './Sparkline'

describe('slotAt', () => {
  it('gives each bar the whole of its slot', () => {
    expect([0, 0.24, 0.26, 0.99].map((x) => slotAt(x, 4))).toEqual([0, 0, 1, 3])
  })

  it('takes the nearest point of a line that runs from edge to edge', () => {
    expect([0, 0.1, 0.2, 0.9, 1].map((x) => slotAt(x, 4, 'edge-to-edge'))).toEqual([0, 0, 1, 3, 3])
  })

  it('stays on the chart when the pointer is just beside it', () => {
    expect([-0.1, 1, 1.2].map((x) => slotAt(x, 4))).toEqual([0, 3, 3])
  })
})

describe('SlotTip', () => {
  it('reads nothing twice to a screen reader: the chart names itself', () => {
    const html = renderToStaticMarkup(
      <SlotTip className="bars" slots={2} whole="3 runs" read={() => ({ title: 'x' })}>
        {(slot) => <svg role="img" aria-label="3 runs" data-slot={slot ?? 'none'} />}
      </SlotTip>,
    )
    expect(html).toBe(
      '<span data-tip="" class="bars"><svg role="img" aria-label="3 runs" data-slot="none"></svg></span>',
    )
  })
})

describe('Sparkline', () => {
  it('draws a bar for each point and leaves the native tooltip of the browser alone', () => {
    const html = renderToStaticMarkup(
      <Sparkline
        label="Last 2 runs: 1 passed, 1 failed"
        points={[
          { value: 60, tone: 'ok', label: 'passed in 1m' },
          { value: 0, tone: 'danger', label: 'failed at once' },
        ]}
      />,
    )
    expect(html.match(/<rect/g)).toHaveLength(2)
    expect(html).toContain('aria-label="Last 2 runs: 1 passed, 1 failed"')
    expect(html).not.toContain('<title>')
  })
})
