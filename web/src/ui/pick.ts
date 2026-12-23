/** The most options a filter draws at once: the others are found by typing. */
export const MOST_OPTIONS = 100

/** What a filter knows of a list of options that is not all here: how many there are, whether others are on their way, and who hears what its reader types while it is open, and null once it closes. */
export type Asked = {
  total?: number
  looking?: boolean
  onAsk?: ((typed: string | null) => void) | undefined
}

export type Cut = { shown: string[]; more: number }

/** The options that fit in a filter and how many are left out of it: the ones that were on when it opened go first, so that a long list never hides what narrows the page. */
export const cutOptions = (options: string[], on: readonly string[], most = MOST_OPTIONS): Cut => {
  if (options.length <= most) return { shown: options, more: 0 }
  const first = options.filter((o) => on.includes(o))
  const others = options.filter((o) => !on.includes(o))
  return { shown: [...first, ...others].slice(0, most), more: options.length - most }
}
