import { describe, expect, it } from 'vite-plus/test'
import { createLeftViews } from './leftViews'

/** A history whose entries are named "page#entry". */
const visiting = (first: string) => {
  const hearers = new Set<() => void>()
  let entry = first
  return {
    entries: {
      key: () => entry,
      page: () => entry.split('#')[0] ?? '',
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

const leaveFor = (to: string) => {
  const { entries, go } = visiting('run#canvas')
  const views = createLeftViews<number>(entries)
  const stop = views.watch('run 7', () => 140)
  go(to)
  stop()
  return { views, go }
}

describe('how a picture was left', () => {
  it('is found again when the reader comes back to its entry', () => {
    const { entries, go } = visiting('run#canvas')
    const views = createLeftViews<number>(entries)
    const stop = views.watch('run 7', () => 140)
    go('log')
    stop()
    expect(views.recall('run 7')).toBeUndefined()
    go('run#canvas')
    expect(views.recall('run 7')).toBe(140)
  })

  it('is told entry by entry while the picture stays on the screen', () => {
    const { entries, go } = visiting('run#canvas')
    const views = createLeftViews<number>(entries)
    let zoom = 140
    const stop = views.watch('run 7', () => zoom)
    go('run#canvas with a job')
    zoom = 60
    go('log')
    stop()
    go('run#canvas with a job')
    expect(views.recall('run 7')).toBe(60)
    go('run#canvas')
    expect(views.recall('run 7')).toBe(140)
  })

  it('is that of the start when the reader comes back to an entry that was left at its start', () => {
    const { entries, go } = visiting('run#canvas')
    const views = createLeftViews<number>(entries)
    let zoom: number | undefined
    views.watch('run 7', () => zoom)
    go('run#canvas with a job')
    zoom = 140
    go('run#timeline')
    go('run#canvas')
    expect(views.recall('run 7')).toBeUndefined()
  })

  it('does not count for another run at the same entry', () => {
    const { entries, go } = visiting('pull request#1')
    const views = createLeftViews<number>(entries)
    views.watch('run 7', () => 140)
    go('log')
    go('pull request#1')
    expect(views.recall('run 8')).toBeUndefined()
  })

  it('is not told by a change of the address inside one entry', () => {
    const { entries, go } = visiting('run#canvas')
    const views = createLeftViews<number>(entries)
    let asked = 0
    views.watch('run 7', () => ++asked)
    go('run#canvas')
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

describe('a new entry of the page where a picture was left', () => {
  it('shows it as it was left, so that a switch to another view and back changes nothing', () => {
    const { views, go } = leaveFor('run#timeline')
    go('run#canvas again')
    expect(views.recall('run 7')).toBe(140)
    expect(views.recall('run 8')).toBeUndefined()
  })

  it('starts afresh after another page was open', () => {
    const { views, go } = leaveFor('run#timeline')
    go('runs')
    go('run#canvas again')
    expect(views.recall('run 7')).toBeUndefined()
  })

  it('starts afresh when it is reached from the other page by a link', () => {
    const { views, go } = leaveFor('runs')
    go('run#canvas again')
    expect(views.recall('run 7')).toBeUndefined()
  })
})
