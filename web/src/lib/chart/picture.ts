/** A line of text of a picture: where its baseline starts, ends or has its middle, and how it is written. */
export type Word = {
  text: string
  x: number
  y: number
  anchor: 'start' | 'middle' | 'end'
  size: number
  weight: string
  family: string
  spacing: number
  color: string
  opacity: number
  halo: { color: string; width: number } | null
}

/** A drawn shape: the name of an SVG element and its attributes. */
export type Mark = { tag: string; at: Record<string, string | number> }

/** Charts taken off the page: their marks and their texts apart, in pixels from the corner of the picture. */
export type Picture = { width: number; height: number; paper: string; marks: Mark[]; words: Word[] }

const ESCAPES: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
}

/** Text that is safe inside an SVG file: the characters of markup escaped, the ones a file may not hold left out. */
export const escaped = (text: string): string =>
  text.replace(/[^\t\n\r\u0020-\uffff]|[\ufffe\uffff]/g, '').replace(/[&<>"']/g, (c) => ESCAPES[c] ?? c)

const round = (v: string | number): string => (typeof v === 'number' ? String(Number(v.toFixed(2))) : v)

const element = (tag: string, at: Record<string, string | number>, inner?: string): string => {
  const list = Object.entries(at)
    .map(([k, v]) => ` ${k}="${escaped(round(v))}"`)
    .join('')
  return inner === undefined ? `<${tag}${list}/>` : `<${tag}${list}>${inner}</${tag}>`
}

const wordOf = (w: Word): string =>
  element(
    'text',
    {
      x: w.x,
      y: w.y,
      'text-anchor': w.anchor,
      'font-size': w.size,
      'font-weight': w.weight,
      'font-family': w.family,
      fill: w.color,
      ...(w.spacing === 0 ? {} : { 'letter-spacing': w.spacing }),
      ...(w.opacity < 1 ? { opacity: w.opacity } : {}),
      ...(w.halo
        ? {
            stroke: w.halo.color,
            'stroke-width': w.halo.width,
            'stroke-linejoin': 'round',
            'paint-order': 'stroke',
          }
        : {}),
    },
    escaped(w.text),
  )

/** The picture as an SVG file that needs nothing else: no style sheet, no variable, no reference. */
export const svgOf = ({ width, height, paper, marks, words }: Picture): string =>
  element(
    'svg',
    {
      xmlns: 'http://www.w3.org/2000/svg',
      width,
      height,
      viewBox: `0 0 ${round(width)} ${round(height)}`,
    },
    [
      element('rect', { width, height, fill: paper }),
      ...marks.map((m) => element(m.tag, m.at)),
      ...words.map(wordOf),
    ].join(''),
  )
