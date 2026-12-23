import { describe, expect, it } from 'vite-plus/test'
import { isPage } from '../app/route'

const sources = import.meta.glob<string>(['../**/*.tsx', '!../**/*.test.tsx'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const PLAIN = /<a\s[^<]*?\bhref=\{(?:href|runHref|settingHref)\(/
const WRITTEN = /<a\s[^<]*?\bhref="([^"]*)"/g

const isPlain = (source: string): boolean =>
  PLAIN.test(source) || [...source.matchAll(WRITTEN)].some(([, to]) => isPage(to ?? ''))

describe('a link to a page of the app', () => {
  it('is a RouteLink, because a plain link loads the app again', () => {
    const plain = Object.keys(sources).filter((file) => isPlain(sources[file] ?? ''))
    expect(plain).toEqual([])
  })
})
