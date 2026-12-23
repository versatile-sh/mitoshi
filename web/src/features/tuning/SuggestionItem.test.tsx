import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { Saving, Scope, Suggestion } from './report'
import { FigureHead, SuggestionItem } from './SuggestionItem'

const saving: Saving = {
  wallS: 90,
  runnerS: 0,
  costMicros: 0,
  monthWallS: 7200,
  monthRunnerS: null,
  monthCostMicros: null,
  storageBytes: 0,
  bestCase: false,
}

const change: Suggestion = {
  id: 'x',
  kind: 'cache',
  repo: 'o/web-shop',
  workflow: 'ci',
  job: 'unit',
  subject: '',
  title: 'Give this job a cache',
  saving,
  method: 'Measured over 12 runs.',
  confidence: 'high',
  caution: 'The key must name the lock file.',
  yaml: 'cache: npm\n',
  edits: ['cache:unit'],
}

const show = (s: Partial<Suggestion> = {}, defaultOpen = false): string =>
  renderToStaticMarkup(<SuggestionItem s={{ ...change, ...s }} columns defaultOpen={defaultOpen} />)

const placeWithin = (within: Scope): string | undefined =>
  /tn-place clip">(.*?)<\/span>/.exec(
    renderToStaticMarkup(<SuggestionItem s={change} columns within={within} />),
  )?.[1]

describe('a change in the list', () => {
  it('has one figure under each name of the head, and a dash where nothing moves', () => {
    const names = renderToStaticMarkup(<FigureHead />)
    for (const name of ['Each run', 'In 30 days', 'Runner cost']) expect(names).toContain(name)
    const html = show()
    expect(html).toContain('−1m 30s')
    expect(html).toContain('−2h')
    expect(html.match(/is-none/g)).toHaveLength(1)
  })

  it('names the job as code and says where it is and how sure the estimate is', () => {
    const html = show()
    expect(html).toContain('>unit</code>')
    expect(html).toContain('web-shop · ci · high confidence')
  })

  it('leaves out what every row of its list has in common', () => {
    expect(placeWithin({ repo: 'o/web-shop' })).toBe('ci · high confidence')
    expect(placeWithin({ repo: 'o/web-shop', workflow: 'ci' })).toBe('high confidence')
  })

  it('holds the text to paste, what to check first and the way to try it once it is open', () => {
    expect(show()).not.toContain('cache: npm')
    const html = show({}, true)
    expect(html).toContain('cache: npm')
    expect(html).toContain('The key must name the lock file.')
    expect(html).toContain('Try it in What if')
  })

  it('offers no trial for a change the model cannot play', () => {
    expect(show({ edits: [] }, true)).not.toContain('What if')
  })
})
