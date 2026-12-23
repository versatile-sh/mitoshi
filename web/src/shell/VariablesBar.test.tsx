import { describe, expect, it } from 'vite-plus/test'
import { repoNames } from './VariablesBar'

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
