import { describe, expect, it } from 'vite-plus/test'
import { placePopover } from './placement'

const view = { width: 1200, height: 800 }
const pop = { width: 320, height: 180 }

describe('placePopover', () => {
  it('goes under a target with room below', () => {
    expect(placePopover({ top: 100, left: 200, width: 300, height: 60 }, pop, view, 12)).toEqual({
      kind: 'below',
      left: 200,
      top: 172,
    })
  })

  it('goes above a target near the bottom edge', () => {
    expect(placePopover({ top: 700, left: 200, width: 300, height: 60 }, pop, view, 12)).toEqual({
      kind: 'above',
      left: 200,
      bottom: 112,
    })
  })

  it('docks when the target fills the viewport', () => {
    expect(placePopover({ top: 20, left: 20, width: 1100, height: 760 }, pop, view, 12)).toEqual({
      kind: 'dock',
    })
  })

  it('docks on a narrow viewport whatever the target', () => {
    expect(
      placePopover({ top: 10, left: 10, width: 100, height: 20 }, pop, { width: 390, height: 800 }, 12),
    ).toEqual({
      kind: 'dock',
    })
  })

  it('keeps the popover inside the right edge', () => {
    const got = placePopover({ top: 100, left: 1100, width: 80, height: 40 }, pop, view, 12)
    expect(got).toMatchObject({ kind: 'below', left: 1200 - 320 - 12 })
  })
})
