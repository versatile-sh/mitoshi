import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { filterHint, filterHits, Filters, filterSummary, type FilterField } from './Filters'

const branch: FilterField = {
  key: 'branch',
  label: 'Branch',
  options: ['main', 'feat/main-menu', 'fix/cache'],
  value: [],
}
const event: FilterField = { key: 'event', label: 'Event', options: ['push', 'schedule'], value: ['push'] }
const kind: FilterField = {
  key: 'ref',
  label: 'Branch type',
  options: ['default', 'pr'],
  value: ['pr', 'default'],
  labels: { default: 'Main branch', pr: 'Pull requests' },
}

const draw = (counted: boolean): string =>
  renderToStaticMarkup(
    <Filters fields={[branch, event, kind]} counted={counted} onChange={() => {}} onClear={() => {}} />,
  )

describe('filterHits', () => {
  it('searches the options of every field at once', () => {
    expect(filterHits([branch, event, kind], 'main').map((f) => [f.key, f.options])).toEqual([
      ['branch', ['main', 'feat/main-menu']],
      ['ref', ['default']],
    ])
  })

  it('has nothing before a letter is typed or when nothing matches', () => {
    expect(filterHits([branch, event], '  ')).toEqual([])
    expect(filterHits([branch, event], 'zzz')).toEqual([])
  })

  it('shows a few options per field, so no field hides the others', () => {
    const many = { ...branch, options: Array.from({ length: 40 }, (_, i) => `feat/${i}`) }
    expect(filterHits([many], 'feat')[0]?.options).toHaveLength(8)
  })
})

describe('filterHint', () => {
  it('names the filters that are there, so the box never offers one that is not', () => {
    expect(filterHint([branch, event])).toBe('Branch, event')
    expect(filterHint([event, branch, kind, branch])).toBe('Event, branch, branch type…')
  })
})

describe('filterSummary', () => {
  it('names the first option and counts the others', () => {
    expect(filterSummary(branch)).toBe('')
    expect(filterSummary(event)).toBe('push')
    expect(filterSummary(kind)).toBe('Pull requests +1')
  })
})

describe('Filters', () => {
  it('counts what is on only where no chip shows it', () => {
    expect(draw(true)).toContain('Filters 2')
    expect(draw(false)).toContain('>Filters<')
  })

  it('names what it counts in its tip', () => {
    expect(draw(true)).toContain('aria-description="Event: push, Branch type: Pull requests +1"')
    expect(draw(false)).not.toContain('aria-description')
  })
})
