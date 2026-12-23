import { describe, expect, it } from 'vite-plus/test'
import { noteSight, turnsInSight } from './turning'

const markOf = () => {
  const attributes = new Set<string>()
  const toggleAttribute = (name: string, on?: boolean): boolean => {
    if (on) attributes.add(name)
    else attributes.delete(name)
    return attributes.has(name)
  }
  return { attributes, toggleAttribute }
}

describe('a mark that turns', () => {
  it('rests while it is out of sight', () => {
    const [near, far] = [markOf(), markOf()]
    noteSight([
      { target: near, isIntersecting: true },
      { target: far, isIntersecting: false },
    ])
    expect([...near.attributes, ...far.attributes]).toEqual(['data-away'])
    noteSight([{ target: far, isIntersecting: true }])
    expect(far.attributes.size).toBe(0)
  })

  it('turns where nothing tells what is in sight', () => {
    expect(turnsInSight(null)).toBeUndefined()
  })
})
