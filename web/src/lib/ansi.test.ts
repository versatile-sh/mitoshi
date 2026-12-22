import { describe, expect, it } from 'vite-plus/test'
import { parseAnsi } from './ansi'

const ESC = '\u001b'
const plain = (text: string) => ({ text, tone: null, bold: false, dim: false })
const textOf = (input: string): string =>
  parseAnsi(input)
    .map((r) => r.text)
    .join('')

describe('parseAnsi', () => {
  describe('with plain text', () => {
    it('gives one run and keeps its lines and tabs', () => {
      expect(parseAnsi('one\n\ttwo')).toEqual([plain('one\n\ttwo')])
      expect(parseAnsi('')).toEqual([])
    })

    it('keeps markup as text, never as something else', () => {
      expect(textOf('<img src=x onerror=alert(1)>')).toBe('<img src=x onerror=alert(1)>')
    })
  })

  describe('with colour codes', () => {
    it('names a tone for a colour and ends it at the reset', () => {
      expect(parseAnsi(`${ESC}[31mExpected${ESC}[39m rest`)).toEqual([
        { ...plain('Expected'), tone: 'danger' },
        plain(' rest'),
      ])
      expect(parseAnsi(`${ESC}[1;32mok${ESC}[0m`)).toEqual([{ ...plain('ok'), tone: 'ok', bold: true }])
      expect(parseAnsi(`${ESC}[2mdim${ESC}[22mnot`)).toEqual([{ ...plain('dim'), dim: true }, plain('not')])
    })

    it('reads the bright colours and passes over a background, a 256 colour and a true colour', () => {
      expect(parseAnsi(`${ESC}[91mx`)[0]?.tone).toBe('danger')
      expect(parseAnsi(`${ESC}[90mx`)[0]?.tone).toBe('muted')
      expect(parseAnsi(`${ESC}[41mx`)).toEqual([plain('x')])
      expect(parseAnsi(`${ESC}[38;5;31;1mx`)).toEqual([{ ...plain('x'), bold: true }])
      expect(parseAnsi(`${ESC}[48;2;31;32;33;33mx`)).toEqual([{ ...plain('x'), tone: 'warn' }])
    })
  })

  describe('with any other control sequence', () => {
    it('drops cursor moves, titles, links and stray control characters, and keeps the words', () => {
      expect(textOf(`a${ESC}[2Kb${ESC}[1;1Hc`)).toBe('abc')
      expect(textOf(`${ESC}]0;title\u0007a`)).toBe('a')
      expect(textOf(`${ESC}]8;;https://x.test${ESC}\\link${ESC}]8;;${ESC}\\`)).toBe('link')
      expect(textOf('a\u0000b\u0008c\rd\u007fe')).toBe('abcde')
    })

    it('leaves no escape character behind for an unfinished one', () => {
      expect(textOf(`a${ESC}[`)).not.toContain(ESC)
      expect(textOf(`a${ESC}`)).toBe('a')
    })
  })
})
