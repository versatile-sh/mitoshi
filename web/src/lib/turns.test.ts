import { describe, expect, it } from 'vite-plus/test'
import { createTurns } from './turns'

const idleBrowser = () => {
  const asked: (() => void)[] = []
  return {
    soon: (run: () => void) => {
      asked.push(run)
      return () => void asked.splice(asked.indexOf(run), 1)
    },
    rest: () => asked.shift()?.(),
    asked: () => asked.length,
  }
}

describe('turns', () => {
  it('come one at a time, in the order they were asked for', () => {
    const { soon, rest } = idleBrowser()
    const inTurn = createTurns(soon)
    const done: string[] = []
    inTurn(() => done.push('a'))
    inTurn(() => done.push('b'))
    expect(done).toEqual([])
    rest()
    expect(done).toEqual(['a'])
    rest()
    expect(done).toEqual(['a', 'b'])
  })

  it('can be given back before they come', () => {
    const { soon, rest, asked } = idleBrowser()
    const inTurn = createTurns(soon)
    const done: string[] = []
    const giveBack = inTurn(() => done.push('a'))
    inTurn(() => done.push('b'))
    giveBack()
    rest()
    expect(done).toEqual(['b'])
    expect(asked()).toBe(0)
  })

  it('wait for the pause only when nobody waited before', () => {
    const pause = idleBrowser()
    const { soon, rest } = idleBrowser()
    const inTurn = createTurns(soon, pause.soon)
    const done: string[] = []
    inTurn(() => done.push('passed by'))()
    expect(pause.asked()).toBe(0)
    inTurn(() => done.push('a'))
    inTurn(() => done.push('b'))
    rest()
    expect(done).toEqual([])
    pause.rest()
    expect(done).toEqual(['a'])
    rest()
    expect(done).toEqual(['a', 'b'])
    expect(pause.asked()).toBe(0)
  })

  it('leave the browser alone once nobody waits', () => {
    const { soon, asked } = idleBrowser()
    const giveBack = createTurns(soon)(() => undefined)
    expect(asked()).toBe(1)
    giveBack()
    expect(asked()).toBe(0)
  })
})
