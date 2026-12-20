import { describe, expect, it } from 'vite-plus/test'
import base from './base.css?raw'

const sources = import.meta.glob<string>('../**/*.tsx', { query: '?raw', import: 'default', eager: true })

describe('screen reader only text', () => {
  it('has one class, visually-hidden, defined in the base styles', () => {
    expect(base).toContain('.visually-hidden {')
  })

  it('never uses a class the styles do not define', () => {
    const offenders = Object.entries(sources)
      .filter(([, text]) => text.includes('"sr-only"') || text.includes("'sr-only'"))
      .map(([file]) => file)
    expect(offenders).toEqual([])
  })
})
