import { describe, expect, it } from 'vite-plus/test'
import { createRooms, type Standing } from './rooms'
import stage from './stage.ts?raw'
import timeStage from './timeStage.ts?raw'

const standingIn = (place: string | null, side?: string): Standing => ({
  closest: () => (place === null ? null : { className: place }),
  dataset: { side },
})

describe('the rooms that surfaces remember', () => {
  it('gives the next surface in a place what the last one there measured', () => {
    const rooms = createRooms<number>()
    rooms.keep(standingIn('panel-frame'), 900)
    rooms.keep(standingIn('panel-frame has-detail'), 600)
    expect(rooms.recall(standingIn('panel-frame'))).toBe(900)
    expect(rooms.recall(standingIn('panel-frame has-detail'))).toBe(600)
  })

  it('knows nothing of a surface that leaves more of its place to the names beside it', () => {
    const rooms = createRooms<number>()
    rooms.keep(standingIn('panel-frame', '240'), 900)
    expect(rooms.recall(standingIn('panel-frame', '240'))).toBe(900)
    expect(rooms.recall(standingIn('panel-frame', '310'))).toBeUndefined()
  })

  it('knows nothing of a place nobody stood in', () => {
    const rooms = createRooms<number>()
    rooms.keep(standingIn('panel-frame'), 900)
    expect(rooms.recall(standingIn(null))).toBeUndefined()
  })
})

const attachOf = (source: string): string =>
  source.slice(source.indexOf('    attach: (el)'), source.indexOf('const stopHands'))

describe.each([
  ['canvas', stage],
  ['timeline', timeStage],
])('the %s as it opens', (_, source) => {
  it('reads no size before the page is laid out, which would lay it out twice', () => {
    const attach = attachOf(source)
    expect(attach).toContain('rooms.recall(el)')
    expect(attach).toContain('new ResizeObserver')
    expect(attach).not.toMatch(
      /measure\(|getComputedStyle|getBoundingClientRect|(client|offset|scroll)(Width|Height|Left|Top)/,
    )
  })
})
