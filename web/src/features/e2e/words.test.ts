import { describe, expect, it } from 'vite-plus/test'

const files = import.meta.glob<string>(
  [
    '../{e2e,flaky,livetests,interface,replay}/*.{ts,tsx}',
    '../../genui/{e2e,E2E,comparison}*.tsx',
    '!../**/*.test.{ts,tsx}',
    '!../../genui/*.test.tsx',
  ],
  { query: '?raw', import: 'default', eager: true },
)

const named =
  /\b(?:head|title|label|top|tip|info|about|text|none|meta|sub|name)\s*[:=]\s*(?:'[^'\n]*'|"[^"\n]*"|`[^`]*`|\{`[^`]*`)/g
const shown = />[^<>{}=;]+</g
const jargon = /\b(?:median|percentile|p50|p95)\b/i

describe('the words of the pages about tests', () => {
  it('say the usual time and the slowest 5%, never a median, a p50 or a p95', () => {
    const said = Object.entries(files).flatMap(([file, code]) =>
      [...(code.match(named) ?? []), ...(code.match(shown) ?? [])]
        .filter((words) => jargon.test(words))
        .map((words) => `${file}: ${words.trim()}`),
    )
    expect(Object.keys(files).length).toBeGreaterThan(80)
    expect(said).toEqual([])
  })
})
