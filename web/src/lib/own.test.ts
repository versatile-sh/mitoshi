import { describe, expect, it } from 'vite-plus/test'
import { own } from './own'

describe('own', () => {
  const map = { a: 1 }

  it('returns an own value', () => {
    expect(own(map, 'a')).toBe(1)
  })

  it.each(['constructor', '__proto__', 'toString', 'hasOwnProperty'])(
    'misses the inherited key %s',
    (key) => {
      expect(own(map, key)).toBeUndefined()
    },
  )
})
