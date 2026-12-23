import { describe, expect, it } from 'vite-plus/test'
import { chainLook, fits, readAuditPage, readChain } from './derive'
import { askedParams, emptyFilters, filtersPlace, isFiltered, readFilters } from './filters'
import { event } from './testData'

describe('readAuditPage', () => {
  it('returns an empty page for a body without entries', () => {
    expect(readAuditPage({ error: 'x' })).toEqual({ entries: [], next: '', more: false })
    expect(readAuditPage([])).toEqual({ entries: [], next: '', more: false })
  })

  it('keeps the order, drops rows with a bad time and carries the cursor', () => {
    const page = readAuditPage({
      entries: [
        {
          seq: 2,
          tenant: 'o',
          t: '2026-12-18T09:00:00Z',
          actor: 'a',
          action: 'login',
          target: '',
          hash: 'x',
        },
        { seq: 1, t: 'bad', actor: 'b' },
        {
          seq: 3,
          tenant: 'o',
          t: '2026-12-18T08:00:00Z',
          action: 'read_runs',
          detail: 'deny rule=r',
          decision: 'deny',
        },
      ],
      next: 'abc',
      more: true,
    })
    expect(page.entries.map((e) => e.seq)).toEqual([2, 3])
    expect(page.entries[1]?.decision).toBe('deny')
    expect(page.next).toBe('abc')
    expect(page.more).toBe(true)
  })
})

const chain = (over: object, ok = true) =>
  chainLook(readChain({ ok, tenants: [{ tenant: 'acme', ok, entries: 12, ...over }] }))

const asked = (over: object) => askedParams({ ...emptyFilters, ...over }, 'America/Sao_Paulo')

describe('the proof that nothing was changed', () => {
  it('says how many entries fit together', () => {
    const look = chainLook(
      readChain({
        ok: true,
        tenants: [
          { tenant: 'acme', ok: true, entries: 12 },
          { tenant: '_system', ok: true, entries: 3 },
        ],
      }),
    )
    expect(look).toMatchObject({ broken: false, text: 'Nothing was changed: 15 entries fit together' })
  })

  it('names the first entry that does not fit, and whose log it is', () => {
    const look = chain({ tenant: '_system', broken_seq: 2, reason: 'row does not match its hash' }, false)
    expect(look).toMatchObject({
      broken: true,
      text: 'Entry 2 of this server does not fit the one before it',
    })
    expect(look.why).toContain('row does not match its hash')
  })

  it('never says that all is well when the server does not', () => {
    expect(
      chainLook(readChain({ ok: false, tenants: [{ tenant: 'acme', ok: true, entries: 1 }] })).broken,
    ).toBe(true)
  })

  it('claims nothing while it waits or when the answer cannot be read', () => {
    expect(chainLook(undefined).text).toContain('Checking')
    expect(chainLook(readChain('nope')).text).toContain('does not say')
  })

  it('explains a log that begins late', () => {
    expect(chain({ anchored: true }).why).toContain('were deleted')
  })
})

describe('the filter of the sample data', () => {
  it('takes what holds the text, in any case', () => {
    expect(fits(event(), asked({ actor: 'ANA', resource: 'Pay' }))).toBe(true)
    expect(fits(event(), asked({ actor: 'bruno' }))).toBe(false)
    expect(fits(event({ actor: '00u8c1', name: 'carla@acme.com' }), asked({ actor: 'Carla' }))).toBe(true)
  })

  it('takes an action and an answer only when they are the same', () => {
    expect(fits(event({ decision: 'deny' }), asked({ action: 'read_runs', decision: 'deny' }))).toBe(true)
    expect(fits(event(), asked({ action: 'read' }))).toBe(false)
    expect(fits(event(), asked({ decision: 'allow' }))).toBe(false)
  })

  it('takes the whole day of the reader', () => {
    const day = asked({ since: '2026-12-18', until: '2026-12-18' })
    const at = (t: string) => fits(event({ t }), day)
    expect(['2026-12-18T02:59:59Z', '2026-12-18T03:00:00Z'].map(at)).toEqual([false, true])
    expect(['2026-12-19T02:59:59Z', '2026-12-19T03:00:00Z'].map(at)).toEqual([true, false])
  })
})

describe('filters in the hash', () => {
  it('round-trips only the non-empty filters', () => {
    const f = { ...emptyFilters, actor: 'ana', decision: 'deny' as const, since: '2026-12-01' }
    const hash = filtersPlace(f)
    expect(hash).toBe('/settings/audit?actor=ana&decision=deny&since=2026-12-01')
    expect(readFilters(hash)).toEqual(f)
  })

  it('drops an unknown decision and a malformed date', () => {
    expect(readFilters('/settings/audit?decision=maybe&since=yesterday')).toEqual(emptyFilters)
  })

  it('has a bare hash when nothing is set', () => {
    expect(filtersPlace(emptyFilters)).toBe('/settings/audit')
    expect(isFiltered(emptyFilters)).toBe(false)
    expect(isFiltered({ ...emptyFilters, resource: 'o/web' })).toBe(true)
  })
})
