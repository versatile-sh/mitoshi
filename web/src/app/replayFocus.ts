export const replayPanes = ['steps', 'error', 'console', 'network', 'source', 'differences'] as const
/** A list beside the page of a replay. */
export type ReplayPane = (typeof replayPanes)[number]

/** What the replay of a test shows: the step, 0 for the one that failed, its page `before` it instead of after, the list beside the page, and the attempt it is compared `against`. */
export type ReplayFocus = { step: number; before?: boolean; pane?: ReplayPane; against?: number }

const whole = (v: string | null, digits: number): number | null =>
  v !== null && /^\d+$/.test(v) && v.length <= digits ? Number(v) : null

/** Reads the replay an address opens; an address without a step opens none. */
export const replayFocus = (query: URLSearchParams): { replay?: ReplayFocus } => {
  const step = whole(query.get('replay'), 6)
  if (step === null) return {}
  const pane = replayPanes.find((p) => p === query.get('show'))
  const against = whole(query.get('with'), 3)
  return {
    replay: {
      step,
      ...(query.get('side') === 'before' ? { before: true } : {}),
      ...(pane ? { pane } : {}),
      ...(against === null ? {} : { against }),
    },
  }
}

/** Writes the replay an address opens. */
export const replayQuery = (f: ReplayFocus, q: URLSearchParams): void => {
  q.set('replay', String(f.step))
  if (f.before) q.set('side', 'before')
  if (f.pane) q.set('show', f.pane)
  if (f.against !== undefined) q.set('with', String(f.against))
}

/** The same replay at another step or on the other side of it. */
export const atStep = (f: ReplayFocus, step: number, before: boolean): ReplayFocus => {
  const { before: _, ...rest } = f
  return { ...rest, step, ...(before ? { before } : {}) }
}

/** The same replay beside another attempt with the list of what differs, or alone for null. */
export const besideAttempt = (f: ReplayFocus, against: number | null): ReplayFocus => {
  const { against: _, pane, ...rest } = f
  if (against !== null) return { ...rest, against, pane: 'differences' }
  return { ...rest, ...(pane && pane !== 'differences' ? { pane } : {}) }
}
