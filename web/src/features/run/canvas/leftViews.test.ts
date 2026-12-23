import { describe, expect, it } from 'vite-plus/test'
import { createLeftViews } from './leftViews'

const visiting = (first: string) => {
  const hearers = new Set<() => void>()
  let entry = first
  return {
    entries: {
      key: () => entry,
      onChange: (hear: () => void) => {
        hearers.add(hear)
        return () => void hearers.delete(hear)
      },
    },
    go: (to: string) => {
      entry = to
      for (const hear of hearers) hear()
    },
  }
}

describe('how a picture was left', () => {
  it('is found again when the reader comes back to its entry', () => {
    const { entries, go } = visiting('canvas')
    const views = createLeftViews<number>(entries)
    const stop = views.watch('run 7', () => 140)
    go('log')
    stop()
    expect(views.recall('run 7')).toBeUndefined()
    go('canvas')
    expect(views.recall('run 7')).toBe(140)
  })

  it('is told entry by entry while the picture stays on the screen', () => {
    const { entries, go } = visiting('canvas')
    const views = createLeftViews<number>(entries)
    let zoom = 140
    const stop = views.watch('run 7', () => zoom)
    go('canvas with a job')
    zoom = 60
    go('log')
    stop()
    go('canvas with a job')
    expect(views.recall('run 7')).toBe(60)
    go('canvas')
    expect(views.recall('run 7')).toBe(140)
  })

  it('is forgotten when the reader comes back and leaves it as it is at the start', () => {
    const { entries, go } = visiting('canvas')
    const views = createLeftViews<number>(entries)
    let zoom: number | undefined = 140
    views.watch('run 7', () => zoom)
    go('log')
    go('canvas')
    zoom = undefined
    go('log')
    go('canvas')
    expect(views.recall('run 7')).toBeUndefined()
  })

  it('does not count for another run at the same entry', () => {
    const { entries, go } = visiting('pull request')
    const views = createLeftViews<number>(entries)
    views.watch('run 7', () => 140)
    go('log')
    go('pull request')
    expect(views.recall('run 8')).toBeUndefined()
  })

  it('is not told by a change of the address inside one entry', () => {
    const { entries, go } = visiting('canvas')
    const views = createLeftViews<number>(entries)
    let asked = 0
    views.watch('run 7', () => ++asked)
    go('canvas')
    expect(asked).toBe(0)
  })

  it('is kept for the last fifty entries', () => {
    const { entries, go } = visiting('0')
    const views = createLeftViews<number>(entries)
    views.watch('run 7', () => 140)
    for (let i = 1; i <= 52; i++) go(String(i))
    go('0')
    expect(views.recall('run 7')).toBeUndefined()
    go('20')
    expect(views.recall('run 7')).toBe(140)
  })
})
