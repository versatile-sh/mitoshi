import { useSyncExternalStore } from 'react'
import { CHAR_PX } from './chartKit'

let pen: CanvasRenderingContext2D | null | undefined

const widths = new Map<string, number>()
const KEPT = 4000

const penOf = (): CanvasRenderingContext2D | null => {
  if (pen === undefined)
    pen = typeof document === 'undefined' ? null : document.createElement('canvas').getContext('2d')
  return pen
}

/** The width of a text in pixels in a CSS font, measured once; an estimate where there is no canvas. */
export const textWidth = (text: string, font: string): number => {
  const ctx = penOf()
  if (!ctx) return text.length * CHAR_PX
  const key = `${font}|${text}`
  const known = widths.get(key)
  if (known !== undefined) return known
  ctx.font = font
  const w = ctx.measureText(text).width
  if (widths.size >= KEPT) widths.clear()
  widths.set(key, w)
  return w
}

/** The text cut to a width with an ellipsis, or nothing when fewer than three letters would be left. */
export const fitText = (text: string, room: number, font: string): string => {
  if (textWidth(text, font) <= room) return text
  let lo = 0
  let hi = text.length
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2)
    if (textWidth(`${text.slice(0, mid).trimEnd()}…`, font) <= room) lo = mid
    else hi = mid - 1
  }
  return lo < 3 ? '' : `${text.slice(0, lo).trimEnd()}…`
}

let loads = 0

const onFonts = (changed: () => void): (() => void) => {
  const fonts = typeof document === 'undefined' ? undefined : document.fonts
  const loaded = (): void => {
    loads += 1
    widths.clear()
    changed()
  }
  fonts?.addEventListener('loadingdone', loaded)
  return () => fonts?.removeEventListener('loadingdone', loaded)
}

/** Renders again when a font arrives, because every width measured before it was of another font. */
export const useFonts = (): number =>
  useSyncExternalStore(
    onFonts,
    () => loads,
    () => 0,
  )
