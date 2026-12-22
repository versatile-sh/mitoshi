import { describe, expect, it } from 'vite-plus/test'
import { shortRepo } from './repo'

describe('shortRepo', () => {
  it('drops the owner inside its own organization, whatever the case', () => {
    expect(shortRepo('Acme/web-shop', 'acme')).toBe('web-shop')
  })

  it('keeps the owner of another organization and where none is chosen', () => {
    expect(shortRepo('other/web-shop', 'acme')).toBe('other/web-shop')
    expect(shortRepo('acme/web-shop', '')).toBe('acme/web-shop')
  })
})
