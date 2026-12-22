/** What the views Interface and Accessibility of the Tests tab show, kept in the hash query: the list with its filters, the open `page` of the application with what its map picks out (`only`, a control, a window size), and the open problem. */
export type SurfaceFocus = {
  list?: string
  state?: string[]
  kind?: string[]
  place?: string[]
  severity?: string[]
  rule?: string[]
  page?: string
  only?: string
  screen?: string
  control?: string
  problem?: string
}

const one = ['list', 'page', 'only', 'screen', 'control', 'problem'] as const
const many = ['state', 'kind', 'place', 'severity', 'rule'] as const

/** Reads the part of a hash query that is about the interface; an empty value is left out. */
export const readSurface = (query: URLSearchParams): SurfaceFocus => {
  const focus: SurfaceFocus = {}
  for (const k of one) {
    const v = query.get(k)
    if (v) focus[k] = v
  }
  for (const k of many) {
    const v = query.getAll(k).filter(Boolean)
    if (v.length > 0) focus[k] = v
  }
  return focus
}

/** Writes it back, each filter once for every value. */
export const writeSurface = (focus: SurfaceFocus, query: URLSearchParams): void => {
  for (const k of one) if (focus[k]) query.set(k, focus[k])
  for (const k of many) for (const v of focus[k] ?? []) query.append(k, v)
}
