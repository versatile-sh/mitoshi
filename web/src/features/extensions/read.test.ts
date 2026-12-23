import { describe, expect, it } from 'vite-plus/test'
import { fillLink, prValues, readParts, repoValues, runValues } from './read'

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

  it('knows all that the server lets a link on a pull request name', () => {
    const pr = { repo: 'acme/shop', number: 12, branch: 'feat/cart', head_sha: 'c0ffee1' }
    const url = 'https://l.example.com/{owner}/{name}/{number}?repo={repo}&branch={branch}&commit={sha}'
    expect(fillLink(url, prValues(pr))).toBe(
      'https://l.example.com/acme/shop/12?repo=acme%2Fshop&branch=feat%2Fcart&commit=c0ffee1',
    )
  })
})
