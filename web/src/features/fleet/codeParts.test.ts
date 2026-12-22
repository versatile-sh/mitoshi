import { describe, expect, it } from 'vite-plus/test'
import { codeParts } from './codeParts'

describe('codeParts', () => {
  it('sets what stands between backticks as code', () => {
    expect(codeParts('Run `go test` alone')).toEqual([
      { text: 'Run ', code: false },
      { text: 'go test', code: true },
      { text: ' alone', code: false },
    ])
  })

  it('leaves a single backtick as text', () => {
    expect(codeParts('a ` b').every((p) => !p.code)).toBe(true)
    expect(codeParts('plain')).toEqual([{ text: 'plain', code: false }])
  })
})
