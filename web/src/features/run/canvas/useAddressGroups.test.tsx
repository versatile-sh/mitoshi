import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { href, ShownPlaceProvider, type Route } from '../../../app/route'
import { useAddressGroups } from './useAddressGroups'

const Told = () => {
  const { open, shut } = useAddressGroups()
  return <p>{`open: ${open.join(', ')}; shut: ${shut.join(', ')}`}</p>
}

const told = (route: Route): string =>
  renderToStaticMarkup(
    <ShownPlaceProvider value={href(route)}>
      <Told />
    </ShownPlaceProvider>,
  )

const run = { name: 'run', repo: 'acme/shop', id: 7, attempt: 1 } as const

describe('useAddressGroups', () => {
  it('tells which groups the address of a run opens and folds', () => {
    expect(told({ ...run, open: ['test', 'e2e'], shut: ['fuzz'] })).toBe('<p>open: test, e2e; shut: fuzz</p>')
  })

  it('tells of none where the address names none', () => {
    expect(told(run)).toBe('<p>open: ; shut: </p>')
    expect(told({ name: 'pr', repo: 'acme/shop', number: 7 })).toBe('<p>open: ; shut: </p>')
  })
})
