import type { Rect } from './types'

export type Transform = { x: number; y: number; k: number }
export type Size = { w: number; h: number }
export type Bounds = { width: number; height: number }

export const MIN_K = 0.1
export const MAX_K = 2.5
export const ZOOM_STEP = 1.2

const clamp = (v: number, lo: number, hi: number): number => Math.min(hi, Math.max(lo, v))

export const fitTransform = (b: Bounds, s: Size, margin = 16): Transform => {
  if (s.w <= 0 || s.h <= 0) return { x: 0, y: 0, k: 1 }
  const k = clamp(Math.min((s.w - margin * 2) / b.width, (s.h - margin * 2) / b.height), MIN_K, 1)
  return { k, x: (s.w - b.width * k) / 2, y: (s.h - b.height * k) / 2 }
}

export const zoomAt = (t: Transform, factor: number, cx: number, cy: number): Transform => {
  const k = clamp(t.k * factor, MIN_K, MAX_K)
  const f = k / t.k
  return { k, x: cx - (cx - t.x) * f, y: cy - (cy - t.y) * f }
}

export const zoomTo = (t: Transform, k: number, cx: number, cy: number): Transform =>
  zoomAt(t, k / t.k, cx, cy)

export const panBy = (t: Transform, dx: number, dy: number): Transform => ({ ...t, x: t.x + dx, y: t.y + dy })

export const centerOn = (t: Transform, s: Size, wx: number, wy: number): Transform => ({
  ...t,
  x: s.w / 2 - wx * t.k,
  y: s.h / 2 - wy * t.k,
})

export const visibleRect = (t: Transform, s: Size) => ({
  x: -t.x / t.k,
  y: -t.y / t.k,
  w: s.w / t.k,
  h: s.h / t.k,
})

export const isVisible = (
  t: Transform,
  s: Size,
  r: { x: number; y: number; w: number; h: number },
): boolean => {
  const v = visibleRect(t, s)
  return r.x >= v.x && r.y >= v.y && r.x + r.w <= v.x + v.w && r.y + r.h <= v.y + v.h
}

export const FRAME_MIN_K = 0.6

export const frameRect = (s: Size, r: Rect, margin = 32): Transform => {
  if (s.w <= 0 || s.h <= 0) return { x: 0, y: 0, k: 1 }
  const k = clamp(Math.min((s.w - margin * 2) / r.w, (s.h - margin * 2) / r.h), FRAME_MIN_K, 1)
  const fits = (extent: number, room: number): boolean => extent * k <= room - margin * 2
  return {
    k,
    x: fits(r.w, s.w) ? (s.w - r.w * k) / 2 - r.x * k : margin - r.x * k,
    y: fits(r.h, s.h) ? (s.h - r.h * k) / 2 - r.y * k : margin - r.y * k,
  }
}

export const union = (a: Rect, b: Rect): Rect => {
  const x = Math.min(a.x, b.x)
  const y = Math.min(a.y, b.y)
  return { x, y, w: Math.max(a.x + a.w, b.x + b.w) - x, h: Math.max(a.y + a.h, b.y + b.h) - y }
}
