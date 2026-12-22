import { describe, expect, it } from 'vite-plus/test'
import { escaped, svgOf, type Picture, type Word } from './picture'

const word = (over: Partial<Word> = {}): Word => ({
  text: 'Median',
  x: 10,
  y: 20,
  anchor: 'start',
  size: 12,
  weight: '400',
  family: 'Noto Sans',
  spacing: 0,
  color: 'rgb(1, 2, 3)',
  opacity: 1,
  halo: null,
  ...over,
})

const picture = (over: Partial<Picture> = {}): Picture => ({
  width: 300,
  height: 120.456,
  paper: 'rgb(255, 255, 255)',
  marks: [],
  words: [],
  ...over,
})

describe('escaped', () => {
  it('leaves nothing of a markup that came with a name', () => {
    expect(escaped(`<script>alert("1")</script> & 'x'`)).toBe(
      '&lt;script&gt;alert(&quot;1&quot;)&lt;/script&gt; &amp; &#39;x&#39;',
    )
  })

  it('drops the characters an XML file may not hold', () => {
    expect(escaped('a\u0000b\u0008c\ufffe')).toBe('abc')
  })

  it('keeps accents, emoji and other scripts', () => {
    expect(escaped('ação 🚀 日本')).toBe('ação 🚀 日本')
  })
})

describe('svgOf', () => {
  it('is a file of the size of the picture on the paper of the theme', () => {
    const svg = svgOf(picture())
    expect(svg).toContain('<svg xmlns="http://www.w3.org/2000/svg" width="300" height="120.46"')
    expect(svg).toContain('viewBox="0 0 300 120.46"')
    expect(svg).toContain('<rect width="300" height="120.46" fill="rgb(255, 255, 255)"/>')
  })

  it('draws the marks first and writes the words over them', () => {
    const svg = svgOf(picture({ marks: [{ tag: 'path', at: { d: 'M0,0L9,9' } }], words: [word()] }))
    expect(svg.indexOf('<path d="M0,0L9,9"/>')).toBeLessThan(svg.indexOf('>Median</text>'))
  })

  it('escapes the text and every attribute', () => {
    const svg = svgOf(picture({ words: [word({ text: '</text><script>', family: '"><script>' })] }))
    expect(svg).not.toContain('<script')
    expect(svg).toContain('&lt;/text&gt;&lt;script&gt;')
  })

  it('needs no variable, no style and nothing from another file', () => {
    const svg = svgOf(picture({ words: [word({ halo: { color: 'rgb(0, 0, 0)', width: 3 } })] }))
    expect(svg).not.toMatch(/var\(|<style|href|url\(/)
    expect(svg).toContain('paint-order="stroke"')
  })
})
