import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { orderAfter, pickedFirst, ticked, usePickedFirst, type Order } from './pickedFirst'

const rows = ['vtc', 'mitoshi', 'web-shop', 'site'].map((id, at) => ({ id, seconds: 90 - at }))

const ids = (list: readonly { id: string }[]): string[] => list.map((r) => r.id)

const blank = (id: string) => ({ id, seconds: Number.NaN })

const List = () => usePickedFirst({ rows, picked: ['site'], onPick: undefined })[0].map((r) => `${r.id} `)

const from = (picked: string[]): Order => ({ seen: picked, first: picked, pressed: null })

describe('ticked', () => {
  it('adds a name and takes it out again', () => {
    expect(ticked(['vtc'], 'site')).toEqual(['vtc', 'site'])
    expect(ticked(['vtc', 'site'], 'vtc')).toEqual(['site'])
  })
})

describe('pickedFirst', () => {
  it('puts what is picked at the top, each part in its own order', () => {
    expect(ids(pickedFirst(rows, ['site', 'mitoshi']))).toEqual(['mitoshi', 'site', 'vtc', 'web-shop'])
  })

  it('leaves the list as it is while nothing is picked', () => {
    expect(pickedFirst(rows, [])).toBe(rows)
  })

  it('has a row for a picked name that the list does not know', () => {
    expect(ids(pickedFirst(rows, ['new-repo', 'site'], blank))).toEqual([
      'site',
      'new-repo',
      'vtc',
      'mitoshi',
      'web-shop',
    ])
    expect(ids(pickedFirst(rows, ['new-repo']))).toEqual(ids(rows))
  })
})

describe('orderAfter', () => {
  it('moves nothing when a box of the list was pressed', () => {
    const after = orderAfter({ ...from(['site']), pressed: 'mitoshi' }, ['site', 'mitoshi'])
    expect(after).toEqual({ seen: ['site', 'mitoshi'], first: ['site'], pressed: null })
    expect(orderAfter({ ...after, pressed: 'site' }, ['mitoshi']).first).toEqual(['site'])
  })

  it('leads with what a filter, a link or the way back picked', () => {
    expect(orderAfter(from([]), ['site']).first).toEqual(['site'])
    expect(orderAfter({ ...from(['site']), pressed: 'site' }, ['site', 'vtc']).first).toEqual(['site', 'vtc'])
  })

  it('is the same order while the same names are picked', () => {
    const was = from(['site', 'vtc'])
    expect(orderAfter(was, ['vtc', 'site'])).toBe(was)
  })
})

describe('usePickedFirst', () => {
  it('draws the picked rows first from the start', () => {
    expect(renderToStaticMarkup(<List />)).toBe('site vtc mitoshi web-shop ')
  })
})
