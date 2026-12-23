import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ShownPlaceProvider } from '../../app/route'
import { EventRow, Facts } from './EventRow'
import { event } from './testData'
import { visitsOf } from './visits'

const refused = (seq: number, minute: string) =>
  event({
    seq,
    t: `2026-12-18T10:${minute}:07Z`,
    decision: 'deny',
    detail: `deny rule=default-deny reason=no rule allows this req=9f2c-${seq} ip=10.0.0.7`,
    hash: `${seq}a1b2c3d4e5f60718`,
  })

const visit = visitsOf([refused(9, '12'), refused(8, '11'), refused(7, '10')], 'UTC')

const plain = (html: string): string => html.replaceAll(/<[^>]+>/g, ' ').replaceAll(/\s+/g, ' ')

beforeEach(() => vi.stubGlobal('location', { pathname: '/', search: '' }))

afterEach(() => vi.unstubAllGlobals())

describe('a row of the audit log', () => {
  it('is a sentence with its answer, and says nothing in codes before it is opened', () => {
    const text = plain(
      renderToStaticMarkup(
        <ShownPlaceProvider value="/settings/audit">
          {visit.map((v) => (
            <EventRow key={v.key} visit={v} org="acme" />
          ))}
        </ShownPlaceProvider>,
      ),
    )
    expect(text).toContain('Ana asked for the runs of payments , 3 times')
    expect(text).toContain('Refused No rule allows this')
    expect(text).not.toMatch(/gh\|1001|read_runs|9a1b2c/)
  })

  it('opens on the codes, each with a button that copies it', () => {
    const [first] = visit
    if (!first) throw new Error('no row')
    const html = renderToStaticMarkup(<Facts visit={first} />)
    for (const code of ['gh|1001/ana', 'read_runs', 'acme/payments', '2026-12-18 10:12:07 UTC', '9f2c-9'])
      expect(plain(html)).toContain(code)
    expect(plain(html)).toContain('from 10.0.0.7')
    expect(html).toContain('aria-label="Copy the hash"')
    expect(html).toContain('aria-label="Copy the hash of entry 7"')
    expect(plain(html)).toContain('entry 9 of acme')
  })
})
