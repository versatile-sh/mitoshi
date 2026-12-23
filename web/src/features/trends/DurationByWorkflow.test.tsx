import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { runAt } from '../repos/runAt.fixture'
import { bucketsFor } from './derive'
import { DurationByWorkflow } from './DurationByWorkflow'

const AT = '2026-12-20T10:00:00Z'

const run = (workflow: string, duration_s: number): RunSummary => ({
  ...runAt(AT),
  workflow,
  duration_s,
  conclusion: 'success',
})

const frameOf = (runs: RunSummary[]) =>
  bucketsFor(runs, { kind: 'preset', preset: '24h' }, false, Date.parse(AT), false, 'UTC')

const drawn = (runs: RunSummary[]): string =>
  renderToStaticMarkup(<DurationByWorkflow frame={frameOf(runs)} runs={runs} />)

const namesIn = (html: string): string[] =>
  [...html.matchAll(/<span class="clip">([^<]*)<\/span>/g)].map((m) => m[1] ?? '')

describe('DurationByWorkflow', () => {
  it('names each workflow with the time its line ends with', () => {
    const html = drawn([run('ci', 1320), run('lint', 115)])
    expect(namesIn(html)).toEqual(['ci', 'lint'])
    expect(html).toContain('>22m 00s</span>')
    expect(html).toContain('>1m 55s</span>')
  })

  it('names what is left by how many there are, and one alone by its name', () => {
    const own = ['a', 'b', 'c'].flatMap((name) => [run(name, 60), run(name, 60)])
    expect(namesIn(drawn([...own, run('d', 9), run('e', 9)]))).toEqual(['a', 'b', 'c', '2 others'])
    expect(namesIn(drawn([...own, run('d', 9)]))).toEqual(['a', 'b', 'c', 'd'])
  })
})
