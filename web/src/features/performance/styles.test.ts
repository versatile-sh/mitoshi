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

const reached = (entry: string): Set<string> => {
  const seen = new Set<string>()
  const left = [entry]
  for (let path = left.pop(); path; path = left.pop()) {
    if (seen.has(path)) continue
    seen.add(path)
    for (const m of (sources.get(path) ?? '').matchAll(/(?:from|import)\s+'(\.[^']+)'/g)) {
      const next = target(path, m[1] ?? '')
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
