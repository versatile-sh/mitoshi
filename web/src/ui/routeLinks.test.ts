import { describe, expect, it } from 'vite-plus/test'

const sources = import.meta.glob<string>(['../**/*.tsx', '!../**/*.test.tsx'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const PLAIN = /<a\s[^<]*?\bhref=\{(?:href|runHref|settingHref)\(/

describe('a link to a page of the app', () => {
  it('is a RouteLink, because a plain link loads the app again', () => {
    const plain = Object.keys(sources).filter((file) => PLAIN.test(sources[file] ?? ''))
    expect(plain).toEqual([])
  })
})
