import { describe, expect, it } from 'vite-plus/test'
import config from '../../../public/demo/config.json'
import { badgeMarkdown, badgePath, badgeYaml, readBadges } from './badgeText'

const newest = { branch: '', workflow: '' }
const site = { origin: 'https://ci.example.com', pathname: '/mitoshi/' }

const targets = (markdown: string): string[] => {
  const whole = /^\[!\[Browser tests\]\(([^\s()<>]+)\)\]\(([^\s()<>]+)\)$/.exec(markdown)
  return whole ? whole.slice(1) : []
}

describe('the open badges of a configuration', () => {
  it('reads the repository with the names it opens', () => {
    expect(readBadges(config)).toEqual([
      { repo: 'versatile-sh/vtc', branches: ['release'], workflows: ['e2e', 'browser tests'] },
    ])
  })

  it('has none when the server names none, and no name that is not a text', () => {
    expect(readBadges({ repos: ['acme/shop'] })).toEqual([])
    expect(readBadges(null)).toEqual([])
    expect(
      readBadges({ badges: ['acme/shop', { repo: 'acme/shop', branches: null, workflows: [1, 'e2e'] }] }),
    ).toEqual([{ repo: 'acme/shop', branches: [], workflows: ['e2e'] }])
  })
})

describe('the Markdown of a badge', () => {
  it('has the whole address of the picture and of the tests, also under a path', () => {
    expect(targets(badgeMarkdown('acme/shop', newest, site))).toEqual([
      'https://ci.example.com/mitoshi/badge/acme/shop.svg',
      'https://ci.example.com/mitoshi/#/tests/results/acme/shop',
    ])
    expect(
      targets(badgeMarkdown('acme/shop', newest, { origin: 'http://ci:7788', pathname: '/index.html' }))[0],
    ).toBe('http://ci:7788/badge/acme/shop.svg')
  })

  it('keeps a name that could end the link inside it, and the server reads the same name back', () => {
    for (const name of [
      'release',
      'feat/a b',
      'fix/(1)',
      '100%',
      'a&workflow=b',
      '<b>"\\',
      'ação',
      '](x)',
      '#1?',
    ]) {
      const [picture = ''] = targets(badgeMarkdown('acme/shop', { branch: name, workflow: name }, site))
      const asked = new URL(picture).searchParams
      expect([...asked.entries()]).toEqual([
        ['branch', name],
        ['workflow', name],
      ])
    }
  })

  it('asks only about what was picked', () => {
    expect(badgePath('acme/shop', newest)).toBe('badge/acme/shop.svg')
    expect(badgePath('acme/shop', { branch: '', workflow: 'E2E Tests' })).toBe(
      'badge/acme/shop.svg?workflow=E2E+Tests',
    )
  })
})

describe('the lines of the configuration', () => {
  it('list one repository', () => {
    expect(badgeYaml('acme/shop')).toBe('badges:\n  - { repo: acme/shop }')
  })
})
