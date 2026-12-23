import { describe, expect, it } from 'vite-plus/test'
import tokens from '../ui/tokens.css?raw'
import { EASE, MOTION } from './motion'

const duration = (name: string): number => {
  const found = new RegExp(`--duration-${name}:\\s*(?:(\\d+)ms|var\\(--duration-(\\w+)\\))`).exec(tokens)
  if (found?.[1]) return Number(found[1])
  return found?.[2] ? duration(found[2]) : Number.NaN
}

describe('MOTION', () => {
  it('lasts as long as the duration tokens the exit animations use', () => {
    expect(MOTION.leave).toBe(duration('leave'))
    expect(MOTION.unseen).toBe(duration('unseen'))
    expect(MOTION.out).toBe(duration('out'))
    expect(MOTION.fast).toBe(duration('fast'))
    expect(MOTION.settle).toBe(duration('settle'))
    expect(MOTION.morph).toBe(duration('morph'))
  })

  it('never lets anything last longer than a third of a second', () => {
    for (const ms of Object.values(MOTION)) expect(ms).toBeLessThanOrEqual(320)
  })
})

describe('EASE', () => {
  it('uses the curves of the easing tokens', () => {
    expect(tokens).toContain(`--ease-settle: ${EASE.settle};`)
    expect(tokens).toContain(`--ease-glide: ${EASE.glide};`)
  })
})
