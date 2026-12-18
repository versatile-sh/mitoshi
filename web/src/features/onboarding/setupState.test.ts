import { describe, expect, it } from 'vite-plus/test'
import { parseSetup } from './setupState'

describe('parseSetup', () => {
  it('starts open with nothing confirmed when nothing is stored', () => {
    expect(parseSetup(null)).toEqual({ dismissed: false, confirmed: [] })
  })

  it('reads a saved state', () => {
    expect(parseSetup('{"dismissed":true,"confirmed":["ai"]}')).toEqual({
      dismissed: true,
      confirmed: ['ai'],
    })
  })

  it('falls back to an open guide on corrupt or foreign data', () => {
    expect(parseSetup('{nope')).toEqual({ dismissed: false, confirmed: [] })
    expect(parseSetup('42')).toEqual({ dismissed: false, confirmed: [] })
  })

  it('keeps only what it understands', () => {
    expect(parseSetup('{"dismissed":"yes","confirmed":[1,"ai"]}')).toEqual({
      dismissed: false,
      confirmed: ['ai'],
    })
  })
})
