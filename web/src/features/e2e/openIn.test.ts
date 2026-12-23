import { describe, expect, it } from 'vite-plus/test'
import { parseRoute } from '../../app/route'
import { listedKey, openedIn, openHref, type ResultsRoute } from './openIn'

const row = { repo: 'acme/shop', id: 'ab12' }
const fleet: ResultsRoute = { name: 'e2e', tab: 'tests', q: 'cart' }
const one: ResultsRoute = { name: 'e2e', only: 'acme/shop', tab: 'errors' }

const reread = (route: ResultsRoute): ResultsRoute | null => {
  const read = parseRoute(openHref(route, row))
  return read.name === 'e2e' ? read : null
}

describe('a row that is open beside its list', () => {
  it('is in the address, which keeps the list it was opened in', () => {
    expect(reread(fleet)).toEqual({ ...fleet, open: listedKey(row) })
    expect(reread(one)).toEqual({ ...one, open: listedKey(row) })
  })

  it('is found again from the address, with its repository', () => {
    for (const route of [fleet, one]) {
      const read = reread(route)
      expect(read && openedIn(read)).toEqual(row)
    }
  })

  it('is closed by the address of the list alone', () => {
    expect(openHref({ ...fleet, open: listedKey(row) }, null)).toBe('/tests?tab=tests&q=cart')
    expect(openedIn(fleet)).toBeNull()
  })

  it('is none when the address names no repository, or another one than the only one of the list', () => {
    for (const open of ['ab12', 'acme/shop', 'acme/shop/'])
      expect(openedIn({ ...fleet, open }), open).toBeNull()
    expect(openedIn({ ...one, open: 'acme/api/ab12' })).toBeNull()
  })
})
