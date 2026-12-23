import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { count } from '../lib/format'
import type { Asked } from './pick'
import { PickPanel } from './sdk/MultiSelect'

const draw = (options: string[], asked: Asked = {}, value: string[] = []): string =>
  renderToStaticMarkup(
    <PickPanel label="Branch" options={options} value={value} onChange={() => {}} {...asked} />,
  )

const drawn = (out: string): number => out.match(/data-slot="listbox-item"/g)?.length ?? 0

const branches = Array.from({ length: 1000 }, (_, i) => `feat/${i}`)

describe('an open filter', () => {
  it('draws every option of a short list and says no more', () => {
    const out = draw(['main', 'dev'])
    expect(drawn(out)).toBe(2)
    expect(out).not.toContain('more, type')
  })

  it('draws a hundred of a thousand options and says how to reach the others', () => {
    const out = draw(branches)
    expect(drawn(out)).toBe(100)
    expect(out).toContain('900 more, type to find one')
  })

  it('counts the options that the server kept back', () => {
    const out = draw(['main', 'dev'], { total: 1412 })
    expect(out).toContain(`${count(1410)} more, type to find one`)
  })

  it('says that it is still looking before it calls a list empty', () => {
    expect(draw([], { total: 0, looking: true })).toContain('Looking…')
    expect(draw([], { total: 0 })).toContain('Nothing to choose from yet')
  })

  it('shows an option that is on, however far down a long list it stands', () => {
    expect(draw(branches, {}, ['feat/999'])).toMatch(/aria-selected="true"[^>]*>.*?feat\/999/)
  })
})
