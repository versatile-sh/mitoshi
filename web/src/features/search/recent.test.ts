import { describe, expect, it } from 'vite-plus/test'
import { parsePlaces, placeOf, withName, withPlace } from './recent'

describe('a place to go back to', () => {
  it('is the thing on screen, whatever tab, job or filter is open in it', () => {
    expect(placeOf('#/run/acme/web/7/2?tab=jobs&job=3&step=1')).toBe('#/run/acme/web/7/2')
    expect(placeOf('#/pr/acme/web/7?tab=files')).toBe('#/pr/acme/web/7')
    expect(placeOf('#/r/acme/web/logs')).toBe('#/r/acme/web')
    expect(placeOf('#/r/acme/web/workflows?wf=ci.yml&view=file')).toBe('#/r/acme/web/workflows?wf=ci.yml')
    expect(placeOf('#/runs?status=failed&q=x')).toBe('#/runs')
    expect(placeOf('#/?tab=trends')).toBe('#/')
    expect(placeOf('#/settings/display?at=theme')).toBe('#/settings/display')
  })

  it('is none on the way in and where nothing was found', () => {
    for (const hash of ['#/login', '#/setup?token=x', '#/no/such/page']) expect(placeOf(hash)).toBeNull()
  })
})

describe('the places opened lately', () => {
  it('have the last one first, each of them once', () => {
    const first = withPlace([], { to: '#/run/acme/web/7/1', label: 'Bump', detail: 'ci #7', own: 5 })
    const second = withPlace(first, { to: '#/runs' })
    expect(withPlace(second, { to: '#/run/acme/web/7/1' })).toEqual([
      { to: '#/run/acme/web/7/1', label: 'Bump', detail: 'ci #7', own: 5 },
      { to: '#/runs' },
    ])
  })

  it('take a name that comes later without a change of their order', () => {
    const places = [{ to: '#/runs' }, { to: '#/pr/acme/web/7' }]
    expect(withName(places, '#/pr/acme/web/7', { label: 'Speed up' })).toEqual([
      { to: '#/runs' },
      { to: '#/pr/acme/web/7', label: 'Speed up' },
    ])
    expect(withName(places, '#/pr/acme/web/8', { label: 'Gone' })).toEqual(places)
  })

  it('are never more than a dozen', () => {
    const many = Array.from({ length: 20 }, (_, i) => ({ to: `#/pr/acme/web/${i + 1}` }))
    expect(many.reduce(withPlace, [])).toHaveLength(12)
    expect(parsePlaces(JSON.stringify(many))).toHaveLength(12)
  })

  it('leave out what is damaged or leads out of the app', () => {
    const stored = [{ to: '#/runs' }, { to: 'https://example.com' }, { to: '#/login' }, 'x', null, { to: 4 }]
    expect(parsePlaces(JSON.stringify(stored))).toEqual([{ to: '#/runs' }])
    for (const broken of [null, '', '{', '{}']) expect(parsePlaces(broken)).toEqual([])
  })
})
