export type Transform = { x: number; y: number; k: number }
export type Size = { w: number; h: number }
export type Bounds = { width: number; height: number }

export const MIN_K = 0.25
export const MAX_K = 2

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
