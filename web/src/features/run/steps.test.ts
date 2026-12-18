import { describe, expect, it } from 'vite-plus/test'
import { stepLabel } from './steps'

describe('stepLabel', () => {
  it('strips the Run prefix and shortens a pinned action', () => {
    const name = 'Run actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1'
    expect(stepLabel(name)).toEqual({ text: 'actions/checkout@3d3c42e', full: name })
  })
  it('keeps the Post marker', () => {
    expect(stepLabel('Post Run actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1').text).toBe(
      'Post actions/checkout@3d3c42e',
    )
  })
  it('leaves other names alone', () => {
    expect(stepLabel('Set up job').text).toBe('Set up job')
    expect(stepLabel('Complete job').text).toBe('Complete job')
  })
  it('keeps the first line of a command and cuts a long one', () => {
    expect(stepLabel('Run go test ./...\necho done').text).toBe('go test ./...')
    const long = `Run ${'x'.repeat(120)}`
    expect(stepLabel(long).text).toHaveLength(72)
    expect(stepLabel(long).text.endsWith('…')).toBe(true)
    expect(stepLabel(long).full).toBe(long)
  })
})
