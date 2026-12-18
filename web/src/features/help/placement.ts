export type Box = { top: number; left: number; width: number; height: number }
export type Size = { width: number; height: number }

export type Placement =
  | { kind: 'below'; left: number; top: number }
  | { kind: 'above'; left: number; bottom: number }
  | { kind: 'dock' }

export const NARROW = 640

/** Where a tour popover goes: under the target, above it, or docked to the bottom when neither fits. */
export const placePopover = (target: Box, pop: Size, view: Size, gap: number): Placement => {
  if (view.width < NARROW) return { kind: 'dock' }
  const left = Math.max(gap, Math.min(target.left, view.width - pop.width - gap))
  const belowTop = target.top + target.height + gap
  if (belowTop + pop.height + gap <= view.height) return { kind: 'below', left, top: belowTop }
  const aboveBottom = view.height - target.top + gap
  if (target.top - gap - pop.height >= gap) return { kind: 'above', left, bottom: aboveBottom }
  return { kind: 'dock' }
}
