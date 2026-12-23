import { describe, expect, it } from 'vite-plus/test'
import { aSummary } from '../features/context/context.fixture'
import { facets } from '../features/fleet/derive'
import { optionsOf, repoNames } from './VariablesBar'

describe('optionsOf', () => {
  it('offers every followed repository and what the runs hold', () => {
    const held = facets([
      aSummary({ repo: 'acme/web', workflow: 'release' }),
      aSummary({ repo: 'acme/web', workflow: 'ci' }),
    ])
    const options = optionsOf(['acme/web', 'acme/api'], held)
    expect(options.repo).toEqual(['acme/api', 'acme/web'])
    expect(options.workflow).toEqual(['ci', 'release'])
  })
})

describe('repoNames', () => {
  it('calls a repository of the own organization by its name alone', () => {
    expect(repoNames(['acme/web-shop', 'other/web-shop'], 'acme')).toEqual({
      'acme/web-shop': 'web-shop',
      'other/web-shop': 'other/web-shop',
    })
  })

  it('keeps the whole names while no organization is known', () => {
    expect(repoNames(['acme/web-shop'], '')).toEqual({ 'acme/web-shop': 'acme/web-shop' })
  })
})
