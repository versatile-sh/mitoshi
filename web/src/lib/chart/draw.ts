import { svgOf, type Mark, type Picture, type Word } from './picture'
import { chartsIn } from './source'

/** What answers the pointer or a screen reader and is no part of the picture. */
const SKIP =
  '.ch-tip, .ch-cross, .ch-guides, .ch-heat-at, .chart-band, .fp-cursor, .visually-hidden, [aria-live], .ch-key[aria-pressed="false"], .is-off'

const SHAPES = new Set(['path', 'rect', 'circle', 'ellipse', 'line', 'polyline', 'polygon'])

const PLACE = [
  'd',
  'x',
  'y',
  'width',
  'height',
  'rx',
  'ry',
  'cx',
  'cy',
  'r',
  'x1',
  'y1',
  'x2',
  'y2',
  'points',
]

const PAD = 20
const TITLE_GAP = 14
const FAINTEST = 0.01

/** The most pixels of a picture; past it the picture is saved at a lower density. */
const MOST_PIXELS = 24_000_000

type Rect = { left: number; top: number; right: number; bottom: number }

type Ink = { color: string; alpha: number }

type Page = { x: number; y: number; marks: Mark[]; words: Word[]; pen: CanvasRenderingContext2D }

const NONE: Ink = { color: 'none', alpha: 0 }

const byte = (v: number): number => Math.round(Math.min(1, Math.max(0, v)) * 255)

/** A computed color as an opaque one and how much of it shows: a file knows neither the variables nor the newer color spaces of the page. */
const inkOf = (css: string, pen: CanvasRenderingContext2D): Ink => {
  if (css === '' || css === 'none' || css.startsWith('url(')) return NONE
  const plain = /^rgba?\(([\d.]+), ([\d.]+), ([\d.]+)(?:, ([\d.]+))?\)$/.exec(css)
  if (plain) return { color: `rgb(${plain[1]}, ${plain[2]}, ${plain[3]})`, alpha: Number(plain[4] ?? 1) }
  const wide = /^color\(srgb ([\d.e-]+) ([\d.e-]+) ([\d.e-]+)(?: \/ ([\d.e-]+))?\)$/.exec(css)
  if (wide) {
    const [r, g, b] = [byte(Number(wide[1])), byte(Number(wide[2])), byte(Number(wide[3]))]
    return { color: `rgb(${r}, ${g}, ${b})`, alpha: Number(wide[4] ?? 1) }
  }
  pen.clearRect(0, 0, 1, 1)
  pen.fillStyle = css
  pen.fillRect(0, 0, 1, 1)
  const [r = 0, g = 0, b = 0, a = 255] = pen.getImageData(0, 0, 1, 1).data
  return { color: `rgb(${r}, ${g}, ${b})`, alpha: a / 255 }
}

/** The color a gradient starts with, at half its strength, in place of the gradient. */
const washOf = (fill: string, pen: CanvasRenderingContext2D): Ink => {
  const id = /^url\("?#(.+?)"?\)$/.exec(fill)?.[1]
  const stop = id ? document.getElementById(id)?.querySelector('stop') : null
  if (!stop) return NONE
  const style = getComputedStyle(stop)
  const ink = inkOf(style.stopColor, pen)
  return { color: ink.color, alpha: (ink.alpha * Number(style.stopOpacity)) / 2 }
}

const cut = (a: Rect, b: Rect): Rect => ({
  left: Math.max(a.left, b.left),
  top: Math.max(a.top, b.top),
  right: Math.min(a.right, b.right),
  bottom: Math.min(a.bottom, b.bottom),
})

const EVERYWHERE: Rect = { left: -1e6, top: -1e6, right: 1e6, bottom: 1e6 }

const empty = (r: Rect): boolean => r.right - r.left < 0.5 || r.bottom - r.top < 0.5

const box = (el: Element, style: CSSStyleDeclaration, seen: Rect, opacity: number, page: Page): void => {
  const ink = inkOf(style.backgroundColor, page.pen)
  const at = cut(el.getBoundingClientRect(), seen)
  if (ink.alpha * opacity < FAINTEST || empty(at)) return
  const [width, height] = [at.right - at.left, at.bottom - at.top]
  page.marks.push({
    tag: 'rect',
    at: {
      x: at.left - page.x,
      y: at.top - page.y,
      width,
      height,
      rx: Math.min(Number.parseFloat(style.borderTopRightRadius) || 0, width / 2, height / 2),
      fill: ink.color,
      ...(ink.alpha * opacity < 1 ? { 'fill-opacity': ink.alpha * opacity } : {}),
    },
  })
}

/** An element that is only a line, as the dashed one of a legend: its top border and no height of its own. */
const rule = (el: Element, style: CSSStyleDeclaration, seen: Rect, opacity: number, page: Page): void => {
  const width = Number.parseFloat(style.borderTopWidth) || 0
  const at = cut(el.getBoundingClientRect(), seen)
  const ink = inkOf(style.borderTopColor, page.pen)
  if (width === 0 || at.bottom - at.top > width + 0.5 || ink.alpha * opacity < FAINTEST || empty(at)) return
  const y = at.top - page.y + width / 2
  page.marks.push({
    tag: 'line',
    at: {
      x1: at.left - page.x,
      x2: at.right - page.x,
      y1: y,
      y2: y,
      stroke: ink.color,
      'stroke-width': width,
      ...(style.borderTopStyle === 'dashed' ? { 'stroke-dasharray': `${3 * width} ${2 * width}` } : {}),
      ...(ink.alpha * opacity < 1 ? { 'stroke-opacity': ink.alpha * opacity } : {}),
    },
  })
}

const shape = (el: SVGGraphicsElement, style: CSSStyleDeclaration, opacity: number, page: Page): void => {
  const m = el.getScreenCTM()
  if (!m || el.getAttribute('d') === '') return
  const fill = style.fill.startsWith('url(') ? washOf(style.fill, page.pen) : inkOf(style.fill, page.pen)
  const stroke = inkOf(style.stroke, page.pen)
  const strength = {
    fill: fill.alpha * Number(style.fillOpacity) * opacity,
    stroke: stroke.alpha * Number(style.strokeOpacity) * opacity,
  }
  if (strength.fill < FAINTEST && strength.stroke < FAINTEST) return
  const at: Mark['at'] = {}
  for (const name of PLACE) {
    const v = el.getAttribute(name)
    if (v !== null) at[name] = v
  }
  const [a, b, c, d, e, f] = [m.a, m.b, m.c, m.d, m.e - page.x, m.f - page.y].map((n) => Number(n.toFixed(4)))
  at['transform'] = `matrix(${a} ${b} ${c} ${d} ${e} ${f})`
  at['fill'] = strength.fill < FAINTEST ? 'none' : fill.color
  if (strength.fill >= FAINTEST && strength.fill < 1) at['fill-opacity'] = strength.fill
  if (strength.stroke >= FAINTEST) {
    at['stroke'] = stroke.color
    at['stroke-width'] = Number.parseFloat(style.strokeWidth) || 1
    at['stroke-linecap'] = style.strokeLinecap
    at['stroke-linejoin'] = style.strokeLinejoin
    if (strength.stroke < 1) at['stroke-opacity'] = strength.stroke
    if (style.strokeDasharray !== 'none') at['stroke-dasharray'] = style.strokeDasharray
    if (style.vectorEffect !== 'none') at['vector-effect'] = style.vectorEffect
  }
  if (style.shapeRendering === 'crispedges') at['shape-rendering'] = 'crispEdges'
  page.marks.push({ tag: el.tagName, at })
}

const typeOf = (style: CSSStyleDeclaration): Pick<Word, 'weight' | 'family' | 'spacing'> => ({
  weight: style.fontWeight,
  family: style.fontFamily,
  spacing: Number.parseFloat(style.letterSpacing) || 0,
})

const anchors = new Set(['start', 'middle', 'end'])

const isAnchor = (v: string): v is Word['anchor'] => anchors.has(v)

const label = (el: SVGTextElement, style: CSSStyleDeclaration, opacity: number, page: Page): void => {
  const m = el.getScreenCTM()
  const text = el.textContent.trim()
  const ink = inkOf(style.fill, page.pen)
  if (!m || !text || ink.alpha * opacity < FAINTEST) return
  const at = new DOMPoint(
    Number(el.getAttribute('x') ?? 0),
    Number(el.getAttribute('y') ?? 0),
  ).matrixTransform(m)
  const halo = inkOf(style.stroke, page.pen)
  page.words.push({
    ...typeOf(style),
    text,
    x: at.x - page.x,
    y: at.y - page.y,
    anchor: isAnchor(style.textAnchor) ? style.textAnchor : 'start',
    size: Number.parseFloat(style.fontSize) * m.d,
    color: ink.color,
    opacity: ink.alpha * opacity,
    halo: halo.alpha > 0 ? { color: halo.color, width: Number.parseFloat(style.strokeWidth) || 0 } : null,
  })
}

type Line = { text: string; left: number; right: number; top: number; height: number }

/** The lines a text node is broken into on the page. */
const linesOf = (node: Text): Line[] => {
  const range = document.createRange()
  const lines: Line[] = []
  const add = (from: number, to: number, gap: string): void => {
    range.setStart(node, from)
    range.setEnd(node, to)
    const b = range.getBoundingClientRect()
    if (b.width === 0) return
    const last = lines.at(-1)
    const text = node.data.slice(from, to)
    if (last && Math.abs(last.top - b.top) < 2) {
      last.text += gap + text
      last.right = b.right
    } else lines.push({ text, left: b.left, right: b.right, top: b.top, height: b.height })
  }
  for (const m of node.data.matchAll(/\S+/g)) {
    range.setStart(node, m.index)
    range.setEnd(node, m.index + m[0].length)
    if (range.getClientRects().length <= 1) add(m.index, m.index + m[0].length, ' ')
    else for (let i = 0; i < m[0].length; i += 1) add(m.index + i, m.index + i + 1, i === 0 ? ' ' : '')
  }
  return lines
}

const written = (text: string, style: CSSStyleDeclaration): string =>
  style.textTransform === 'uppercase' ? text.toUpperCase() : text

const words = (node: Text, style: CSSStyleDeclaration, seen: Rect, opacity: number, page: Page): void => {
  const ink = inkOf(style.color, page.pen)
  if (ink.alpha * opacity < FAINTEST) return
  const type = typeOf(style)
  const size = Number.parseFloat(style.fontSize)
  page.pen.font = `${type.weight} ${size}px ${type.family}`
  const { fontBoundingBoxAscent: up, fontBoundingBoxDescent: down } = page.pen.measureText('x')
  for (const line of linesOf(node)) {
    if (empty(cut({ ...line, bottom: line.top + line.height }, seen))) continue
    page.words.push({
      ...type,
      text: written(line.text, style),
      x: line.left - page.x,
      y: line.top - page.y + (line.height * up) / Math.max(1, up + down),
      anchor: 'start',
      size,
      color: ink.color,
      opacity: ink.alpha * opacity,
      halo: null,
    })
  }
}

const clips = (style: CSSStyleDeclaration): boolean =>
  style.overflowX !== 'visible' || (style.clipPath !== 'none' && style.clipPath !== '')

const walk = (el: Element, seen: Rect, dim: number, page: Page): void => {
  if (el.matches(SKIP)) return
  const style = getComputedStyle(el)
  const opacity = dim * Number(style.opacity)
  if (style.display === 'none' || style.visibility === 'hidden' || opacity < FAINTEST) return
  if (el instanceof SVGTextElement) {
    label(el, style, opacity, page)
    return
  }
  if (el instanceof SVGGraphicsElement && SHAPES.has(el.tagName)) {
    shape(el, style, opacity, page)
    return
  }
  if (el instanceof SVGUseElement) {
    const drawn = document.getElementById(el.href.baseVal.slice(1))
    if (drawn instanceof SVGGraphicsElement && SHAPES.has(drawn.tagName)) shape(drawn, style, opacity, page)
    return
  }
  if (el instanceof HTMLElement) {
    box(el, style, seen, opacity, page)
    rule(el, style, seen, opacity, page)
  }
  const inside = el instanceof HTMLElement && clips(style) ? cut(seen, el.getBoundingClientRect()) : seen
  for (const n of el.childNodes) {
    if (n instanceof Element) walk(n, inside, opacity, page)
    else if (n instanceof Text && el instanceof HTMLElement) words(n, style, inside, opacity, page)
  }
}

const around = (figures: readonly Element[]): Rect =>
  figures
    .map((f) => f.getBoundingClientRect())
    .reduce<Rect>(
      (all, r) => ({
        left: Math.min(all.left, r.left),
        top: Math.min(all.top, r.top),
        right: Math.max(all.right, r.right),
        bottom: Math.max(all.bottom, r.bottom),
      }),
      { left: 1e6, top: 1e6, right: -1e6, bottom: -1e6 },
    )

const pictureOf = (figures: readonly HTMLElement[], title: string, head: Element): Picture | null => {
  const canvas = document.createElement('canvas')
  const pen = canvas.getContext('2d', { willReadFrequently: true })
  const all = around(figures)
  if (!pen || empty(all)) return null
  const root = getComputedStyle(document.documentElement)
  const style = getComputedStyle(head)
  const size = Math.max(16, Number.parseFloat(style.fontSize))
  const above = PAD + size + TITLE_GAP
  const page: Page = { x: all.left - PAD, y: all.top - above, marks: [], words: [], pen }
  for (const f of figures) walk(f, EVERYWHERE, 1, page)
  return {
    width: all.right - all.left + PAD * 2,
    height: all.bottom - all.top + above + PAD,
    paper: inkOf(root.getPropertyValue('--raised').trim(), pen).color,
    marks: page.marks,
    words: [
      {
        ...typeOf(style),
        text: title,
        x: PAD,
        y: PAD + size * 0.8,
        anchor: 'start',
        size,
        color: inkOf(style.color, pen).color,
        opacity: 1,
        halo: null,
      },
      ...page.words,
    ],
  }
}

const SIDES: Record<Word['anchor'], CanvasTextAlign> = { start: 'left', middle: 'center', end: 'right' }

const write = (w: Word, pen: CanvasRenderingContext2D): void => {
  pen.font = `${w.weight} ${w.size}px ${w.family}`
  pen.letterSpacing = `${w.spacing}px`
  pen.textAlign = SIDES[w.anchor]
  pen.globalAlpha = w.opacity
  if (w.halo) {
    pen.lineJoin = 'round'
    pen.lineWidth = w.halo.width
    pen.strokeStyle = w.halo.color
    pen.strokeText(w.text, w.x, w.y)
  }
  pen.fillStyle = w.color
  pen.fillText(w.text, w.x, w.y)
  pen.globalAlpha = 1
}

const pngOf = async (picture: Picture): Promise<Blob> => {
  const { width, height } = picture
  const density = Math.min(2, Math.sqrt(MOST_PIXELS / (width * height)))
  const canvas = document.createElement('canvas')
  canvas.width = Math.round(width * density)
  canvas.height = Math.round(height * density)
  const pen = canvas.getContext('2d')
  if (!pen) throw new Error('no canvas')
  const marks = new Image()
  marks.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svgOf({ ...picture, words: [] }))}`
  await marks.decode()
  pen.scale(density, density)
  pen.drawImage(marks, 0, 0, width, height)
  for (const w of picture.words) write(w, pen)
  return new Promise((done, fail) => {
    canvas.toBlob((b) => (b ? done(b) : fail(new Error('no picture'))), 'image/png')
  })
}

/** The charts of a panel as they stand, as a file: the colors of the theme, the title and the legend, without what answers the pointer. No request is made; a PNG has twice the size and the fonts of the page, which only a text painted on top of its marks can have. */
export const pictureFile = async (
  form: 'png' | 'svg',
  panel: Element | null,
  title: string,
): Promise<Blob> => {
  const head = panel?.querySelector('.cell-title, .stat-title') ?? panel
  const picture = head
    ? pictureOf(
        chartsIn(panel).map((c) => c.figure),
        title,
        head,
      )
    : null
  if (!picture) throw new Error('no chart')
  return form === 'png' ? pngOf(picture) : new Blob([svgOf(picture)], { type: 'image/svg+xml' })
}
