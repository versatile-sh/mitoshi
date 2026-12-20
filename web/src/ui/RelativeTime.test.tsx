import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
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
