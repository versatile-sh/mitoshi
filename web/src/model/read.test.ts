import { describe, expect, it } from 'vite-plus/test'
import { freshness, list, num, numOrNull, pad, stamp, stepLabel, str, texts } from './read'

describe('freshness', () => {
  it('is what the server sent of it, and nothing for an answer that cannot change', () => {
    expect(freshness({ at: '2026-12-22T10:00:00Z', reading: 2, failures: [] })).toEqual({
      at: '2026-12-22T10:00:00Z',
      reading: 2,
    })
    expect(freshness({ failures: [] })).toEqual({})
    expect(freshness({ at: 5, reading: 'two' })).toEqual({})
  })
})

describe('stepLabel', () => {
  it('strips the Run prefix and the commit of a pinned action', () => {
    const name = 'Run actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1'
    expect(stepLabel(name)).toEqual({ text: 'actions/checkout', full: name })
    expect(stepLabel('Run actions/setup-node@v6').text).toBe('actions/setup-node@v6')
  })
  it('keeps the Post marker', () => {
    expect(stepLabel('Post Run actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1').text).toBe(
      'Post actions/checkout',
    )
  })
  it('leaves other names alone', () => {
    expect(stepLabel('Set up job').text).toBe('Set up job')
    expect(stepLabel('Complete job').text).toBe('Complete job')
  })
  it('keeps the verb of a name that a person wrote', () => {
    expect(stepLabel('Run the browser tests').text).toBe('Run the browser tests')
    expect(stepLabel('Post Run all checks').text).toBe('Post Run all checks')
    expect(stepLabel('Run theme-check .').text).toBe('theme-check .')
  })
  it('keeps the first line of a command and cuts a long one', () => {
    expect(stepLabel('Run go test ./...\necho done').text).toBe('go test ./...')
    const long = `Run ${'x'.repeat(120)}`
    expect(stepLabel(long).text).toHaveLength(72)
    expect(stepLabel(long).text.endsWith('…')).toBe(true)
    expect(stepLabel(long).full).toBe(long)
  })
})

describe('stamp and pad', () => {
  it('shows UTC time without the zone', () => {
    expect(stamp('2026-12-18T10:00:05.123Z')).toBe('2026-12-18 10:00:05')
  })
  it('pads to two digits', () => {
    expect(pad(7)).toBe('07')
    expect(pad(12)).toBe('12')
  })
})

describe('readers', () => {
  it('read a value defensively', () => {
    expect(str(3)).toBe('')
    expect(num('x')).toBe(0)
    expect(num(Infinity, 5)).toBe(5)
    expect(numOrNull(NaN)).toBeNull()
    expect(numOrNull(4)).toBe(4)
    expect(list([{ a: 1 }, 2, null])).toEqual([{ a: 1 }])
    expect(texts(['a', 1, 'b'])).toEqual(['a', 'b'])
  })
})
