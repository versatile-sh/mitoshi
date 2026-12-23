export const prefersReducedMotion = (): boolean =>
  typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches

export const scrollBehavior = (): ScrollBehavior => (prefersReducedMotion() ? 'auto' : 'smooth')

/** Milliseconds of the duration tokens in ui/tokens.css; a test keeps the two in step. */
export const MOTION = { leave: 110, unseen: 120, out: 150, fast: 160, settle: 220, morph: 300 } as const

/** The curves of the easing tokens in ui/tokens.css; a test keeps the two in step. */
export const EASE = {
  settle: 'cubic-bezier(0.2, 0.8, 0.2, 1)',
  glide: 'cubic-bezier(0.45, 0, 0.15, 1)',
} as const
