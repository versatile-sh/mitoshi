import { describe, expect, it } from 'vite-plus/test'
import tokens from '../ui/tokens.css?raw'
import { MOTION } from './motion'

const duration = (name: string): number => {
  const found = new RegExp(`--duration-${name}:\\s*(?:(\\d+)ms|var\\(--duration-(\\w+)\\))`).exec(tokens)
  if (found?.[1]) return Number(found[1])
  return found?.[2] ? duration(found[2]) : Number.NaN
}

describe('MOTION', () => {
  it('lasts as long as the duration tokens the exit animations use', () => {
    expect(MOTION.out).toBe(duration('out'))
    expect(MOTION.fast).toBe(duration('fast'))
    expect(MOTION.settle).toBe(duration('settle'))
  })
})
