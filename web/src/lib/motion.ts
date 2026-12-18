export const prefersReducedMotion = (): boolean =>
  typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches

export const scrollBehavior = (): ScrollBehavior => (prefersReducedMotion() ? 'auto' : 'smooth')

/** Milliseconds of the duration tokens in ui/tokens.css; a test keeps the two in step. */
export const MOTION = { out: 120, fast: 150, settle: 220 } as const
