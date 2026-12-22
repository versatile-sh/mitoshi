import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { absoluteTime } from '../lib/format'
import { RelativeTime } from './RelativeTime'

const AT = '2026-12-19T16:00:00Z'
const NOW = Date.parse('2026-12-20T12:00:00Z')

describe('absoluteTime', () => {
  describe('with an instant', () => {
    it('writes the UTC time with its zone name', () => {
      expect(absoluteTime(AT).utc).toContain('16:00:00')
      expect(absoluteTime(AT).utc.endsWith(' UTC')).toBe(true)
    })

    it('writes a local time next to the zone it is in', () => {
      expect(absoluteTime(AT).local).toMatch(/\d{2}:\d{2}:\d{2} \S+$/)
    })
  })

  describe('with an instant that cannot be read', () => {
    it('says so instead of breaking the page', () => {
      expect(absoluteTime('never').utc).toBe('Invalid Date UTC')
    })
  })

  describe('with a long list of instants', () => {
    it('makes no formatter for each of them, which is what makes a list slow', () => {
      absoluteTime(AT)
      const made = vi.spyOn(Intl, 'DateTimeFormat')
      const locale = vi.spyOn(Date.prototype, 'toLocaleString')
      for (let i = 0; i < 100; i++) absoluteTime(new Date(NOW - i * 1000).toISOString())
      expect(made).not.toHaveBeenCalled()
      expect(locale).not.toHaveBeenCalled()
      vi.restoreAllMocks()
    })
  })
})

describe('RelativeTime', () => {
  describe('with an instant', () => {
    const html = renderToStaticMarkup(<RelativeTime at={AT} now={NOW} />)

    it('keeps the machine readable instant', () => {
      expect(html).toContain(`dateTime="${AT}"`)
    })

    it('reads how long ago it was', () => {
      expect(html).toContain('20 h ago')
    })
  })

  describe('with the short form', () => {
    it('reads the compact age', () => {
      expect(renderToStaticMarkup(<RelativeTime at={AT} now={NOW} short />)).toContain('>20h<')
    })
  })
})
