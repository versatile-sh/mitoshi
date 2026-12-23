import { describe, expect, it } from 'vite-plus/test'

const PAGES =
  /^\/src\/features\/(?:runs|failures|insights|performance|queue|tuning|cost|delivery|logs|fleet|trends)\//

const named = (files: Record<string, unknown>): [path: string, text: string][] =>
  Object.entries(files).map(([path, text]) => [
    new URL(path, 'file:///src/features/performance/').pathname,
    String(text),
  ])

const sheets = named(import.meta.glob('../*/**/*.css', { query: '?raw', import: 'default', eager: true }))
const sources = named(
  import.meta.glob(['../../**/*.ts', '../../**/*.tsx', '!../../**/*.test.*'], {
    query: '?raw',
    import: 'default',
    eager: true,
  }),
)

const times = new Map<string, number>()
const stems = new Set<string>()
for (const [, text] of sources) {
  for (const [word] of text.matchAll(/[\w-]+/g)) times.set(word, (times.get(word) ?? 0) + 1)
  for (const [, stem = ''] of text.matchAll(/([\w-]+-)\$\{/g)) stems.add(stem)
}

const all = (text: string, pattern: RegExp): string[] => [
  ...new Set([...text.matchAll(pattern)].map((m) => m[1] ?? '')),
]

const isStyled = (name: string): boolean => times.has(name) || [...stems].some((s) => name.startsWith(s))

describe('what the pages about the fleet are made of', () => {
  it('has no function and no constant that only its own tests use', () => {
    const alone = sources
      .filter(([path]) => PAGES.test(path))
      .flatMap(([path, text]) =>
        all(text, /^export (?:const|function) (\w+)/gm)
          .filter((name) => (times.get(name) ?? 0) < 2)
          .map((name) => `${path}: ${name}`),
      )
    expect(alone).toEqual([])
  })

  it('has no style that nothing wears', () => {
    const unworn = sheets
      .filter(([path]) => PAGES.test(path))
      .flatMap(([path, text]) =>
        all(text.replaceAll(/\{[^{}]*\}/g, '{}'), /\.(-?[a-z][\w-]*)/gi)
          .filter((name) => !isStyled(name))
          .map((name) => `${path}: ${name}`),
      )
    expect(unworn).toEqual([])
  })
})
