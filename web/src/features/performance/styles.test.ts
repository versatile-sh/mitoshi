import { describe, expect, it } from 'vite-plus/test'

const raw = (files: Record<string, unknown>): Map<string, string> =>
  new Map(
    Object.entries(files).map(([path, text]) => [
      new URL(path, 'file:///src/features/performance/').pathname,
      String(text),
    ]),
  )

const sheets = raw(import.meta.glob('../../**/*.css', { query: '?raw', import: 'default', eager: true }))
const sources = raw(
  import.meta.glob(['../../**/*.ts', '../../**/*.tsx', '!../../**/*.test.*'], {
    query: '?raw',
    import: 'default',
    eager: true,
  }),
)

const target = (from: string, spec: string): string | undefined =>
  ['', '.ts', '.tsx', '/index.ts', '/index.tsx']
    .map((end) => new URL(spec + end, `file://${from}`).pathname)
    .find((p) => sheets.has(p) || sources.has(p))

/** The modules a file brings along. A type brings no code, so it brings no stylesheet either. */
const brought = (path: string): string[] =>
  [
    ...(sources.get(path) ?? '')
      .replace(/import type [^']*'[^']+'/g, '')
      .matchAll(/(?:from|import)\s+'(\.[^']+)'/g),
  ].map((m) => m[1] ?? '')

const reached = (entry: string): Set<string> => {
  const seen = new Set<string>()
  const left = [entry]
  for (let path = left.pop(); path; path = left.pop()) {
    if (seen.has(path)) continue
    seen.add(path)
    for (const spec of brought(path)) {
      const next = target(path, spec)
      if (next) left.push(next)
    }
  }
  return seen
}

const definers = new Map<string, string[]>()
for (const [path, text] of sheets)
  for (const name of new Set([...text.matchAll(/\.([a-z][\w-]*-[\w-]+)/g)].map((m) => m[1] ?? '')))
    definers.set(name, [...(definers.get(name) ?? []), path])

const definedIn = (name: string): string[] => definers.get(name) ?? []

const ofAFeature = (name: string): boolean =>
  definedIn(name).length > 0 && definedIn(name).every((css) => css.startsWith('/src/features/'))

const used = (path: string): string[] =>
  [...(sources.get(path) ?? '').matchAll(/className=(?:"([^"]+)"|\{([^}]+)\})/g)]
    .flatMap((m) => (m[1] ?? m[2] ?? '').split(/[^\w-]+/))
    .filter(ofAFeature)

const boxOf = (path: string, name: string): string | undefined =>
  [...(sheets.get(path) ?? '').matchAll(/([^{}]+)\{[^{}]*?\bcontainer:\s*([^;/]+)\//g)]
    .find((m) => m[2]?.includes(name))?.[1]
    ?.trim()

const folderOf = (path: string): string => path.slice(0, path.lastIndexOf('/'))

const flat = (selector: string): string => {
  const less = selector.replaceAll(/\([^()]*\)/g, '')
  return less === selector ? selector : flat(less)
}

const aloneIn = (text: string): string[] =>
  [...text.matchAll(/([^{}]+)\{/g)]
    .flatMap((m) => flat(m[1] ?? '').split(','))
    .flatMap((one) => /^\.([\w-]+)$/.exec(one.trim())?.[1] ?? [])

const styledBy = new Map<string, Set<string>>()
for (const [path, text] of sheets)
  if (path.startsWith('/src/features/'))
    for (const name of aloneIn(text))
      styledBy.set(name, (styledBy.get(name) ?? new Set()).add(folderOf(path)))

type Rule = { of: string; sets: Set<string> }

const rulesIn = (path: string, container: string): Rule[] => {
  const text = sheets.get(path) ?? ''
  const from = text.indexOf(`@container ${container} {`)
  const body = from < 0 ? '' : text.slice(text.indexOf('{', from) + 1, text.indexOf('\n}\n', from))
  return [...body.matchAll(/([^{}]+)\{([^{}]*)\}/g)].flatMap((m) => {
    const sets = new Set([...(m[2] ?? '').matchAll(/([\w-]+):/g)].map((d) => d[1] ?? ''))
    return (m[1] ?? '').split(/,(?![^(]*\))/).map((of) => ({ of: of.trim(), sets }))
  })
}

describe('a class of a feature', () => {
  it('is styled in one folder only, so that no page changes the look of another', () => {
    const shared = [...styledBy].filter(([, folders]) => folders.size > 1)
    expect(shared.map(([name, folders]) => `${name}: ${[...folders].join(', ')}`)).toEqual([])
  })
})

const within = (of: string): string => of.replace(/^\.dt\.is-stack(\.is-lines)?(\.pf-snug)?/, '')

describe('a table that keeps its columns in half a page', () => {
  const layout = ['display', 'grid-template-columns', 'grid-column', 'order', 'padding-block', 'content']
  it('undoes there what makes a card or a line of a row', () => {
    const snug = rulesIn(
      '/src/features/performance/performance.css',
      'dt (min-width: 32rem) and (max-width: 52rem)',
    )
    const undone = (of: string, property: string): boolean =>
      snug.some((r) => within(r.of) === within(of) && r.sets.has(property))
    const made = rulesIn('/src/ui/parts.css', 'dt (max-width: 52rem)')
      .filter((r) => r.of.startsWith('.dt.is-stack') && !/is-roomy|col-figure/.test(r.of))
      .flatMap((r) => layout.filter((property) => r.sets.has(property)).map((property) => [r.of, property]))
    expect(made.length).toBeGreaterThan(8)
    expect(made.filter(([of = '', property = '']) => !undone(of, property))).toEqual([])
  })
})

describe('the pages about the whole fleet', () => {
  it.each([
    'failures/FleetFailuresPage',
    'insights/FleetInsightsPage',
    'trends/FleetTrendsPage',
    'queue/FleetQueuePage',
    'cost/CostPage',
    'delivery/DeliveryPage',
    'tuning/TuningPage',
  ])('load every stylesheet that %s uses', (page) => {
    const graph = reached(`/src/features/${page}.tsx`)
    const missing = [...graph]
      .filter((path) => path.startsWith('/src/features/'))
      .flatMap((path) =>
        used(path)
          .filter((name) => !definedIn(name).some((css) => graph.has(css)))
          .map((name) => `${name} in ${path}`),
      )
    expect(graph.size).toBeGreaterThan(20)
    expect(missing).toEqual([])
  })
  it('keep the narrow layout of a row whatever the order their stylesheets load in', () => {
    expect(boxOf('/src/features/insights/insights.css', 'rows')).toBe('.ins-list')
    expect(boxOf('/src/features/insights/fleetInsights.css', 'fleet-insights')).toBe('.ins-list.is-fleet')
  })
})
