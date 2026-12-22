import { describe, expect, it } from 'vite-plus/test'
import { addsText, deedText, didText, fillLink, readParts, repoValues, runValues, shortDigest } from './read'
import type { ExtensionInfo } from './types'

const extension = (over: Partial<ExtensionInfo>): ExtensionInfo => ({
  name: 'x',
  state: 'ok',
  loaded_at: '2026-01-15T10:00:00Z',
  adds: [],
  programs: false,
  problems: [],
  did: { runs: 0, findings: 0, messages: 0, reports: 0, results: 0, errors: 0, ms: 0, recent: null },
  ...over,
})

describe('readParts', () => {
  it('reads the panels and links of the configuration', () => {
    const parts = readParts({
      panels: [{ id: 'x:a', extension: 'x', title: 'A', on: ['home', 'moon'], chart: 'rank', since_s: 60 }],
      links: [
        { id: 'x:b', extension: 'x', title: 'B', on: ['run'], url: 'https://logs.example.com/{run_id}' },
      ],
    })
    expect(parts.panels.map((p) => [p.id, p.on, p.chart])).toEqual([['x:a', ['home'], 'rank']])
    expect(parts.links.map((l) => l.url)).toEqual(['https://logs.example.com/{run_id}'])
  })

  it('has nothing without extensions, and leaves out a link that is no web address', () => {
    expect(readParts(undefined)).toEqual({ panels: [], links: [] })
    expect(readParts(null)).toEqual({ panels: [], links: [] })
    expect(readParts({ links: [{ id: 'x:b', url: 'javascript:alert(1)' }] }).links).toEqual([])
  })
})

describe('fillLink', () => {
  it('keeps a value inside its part of the address', () => {
    expect(fillLink('https://l.example.com/{repo}?q={branch}', { repo: 'o/r', branch: 'a&b=c #1' })).toBe(
      'https://l.example.com/o%2Fr?q=a%26b%3Dc%20%231',
    )
  })

  it('is no link when a place has no value', () => {
    expect(fillLink('https://l.example.com/{sha}', { sha: '' })).toBeNull()
    expect(fillLink('https://l.example.com/{sha}', {})).toBeNull()
    expect(fillLink('https://l.example.com/', {})).toBe('https://l.example.com/')
  })

  it('knows the values of a repository and of a run', () => {
    expect(repoValues('acme/shop')).toEqual({ repo: 'acme/shop', owner: 'acme', name: 'shop' })
    const v = runValues({ repo: 'acme/shop', id: 7, attempt: 2, started_at: '1970-01-01T00:00:01Z' })
    expect([v['run_id'], v['attempt'], v['started_ms'], v['completed_ms']]).toEqual([7, 2, 1000, undefined])
  })
})

describe('the words about an extension', () => {
  it('counts what it adds by kind', () => {
    expect(
      addsText(
        extension({
          adds: [
            { kind: 'link', id: 'a' },
            { kind: 'link', id: 'b' },
            { kind: 'test-reader', id: 'c' },
          ],
        }),
      ),
    ).toBe('1 test reader, 2 links')
  })

  it('says what it did, and that it did nothing', () => {
    expect(didText(extension({}))).toBe('Nothing yet since the server started')
    const did = { runs: 3, findings: 1, messages: 0, reports: 0, results: 0, errors: 2, ms: 9, recent: null }
    expect(didText(extension({ did }))).toBe('1 finding in 3 runs, 2 errors')
    expect(deedText({ at: '', kind: 'sink', part: 'a', count: 1, ms: 12 })).toBe('1 message in 12 ms')
    expect(deedText({ at: '', kind: 'sink', part: 'a', count: 0, ms: 12, error: 'answered 500' })).toBe(
      'answered 500',
    )
  })

  it('shortens a digest', () => {
    expect(shortDigest(`sha256:${'ab'.repeat(32)}`)).toBe('abababababab')
  })
})
