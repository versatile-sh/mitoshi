import { describe, expect, it } from 'vite-plus/test'

const sources = import.meta.glob<string>(['./**/*.tsx', '../prs/PrPipeline.tsx'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const EVERY_SECOND = /\buseNow\([^)]*\b1000\b/

describe('the page of a run that goes on', () => {
  it('has one part that follows the clock, so that a second draws what moves and nothing else', () => {
    const readers = Object.entries(sources)
      .filter(([file, source]) => !file.includes('.test.') && EVERY_SECOND.test(source))
      .map(([file]) => file)
    expect(readers.toSorted()).toEqual(['./Compare.tsx', './Moving.tsx'])
  })
})
