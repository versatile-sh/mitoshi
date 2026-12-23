import type { Wire } from './layout'

export type WireLook = 'plain' | 'crit' | 'live'

const joins = ({ from, to }: Wire, boxes: ReadonlySet<string>): boolean =>
  boxes.has(to) && [...from].some((id) => boxes.has(id))

/** The links of a picture as one path for each way they look: into a job that runs, along the longest path, or plain. */
export const wirePaths = (
  wires: readonly Wire[],
  live: ReadonlySet<string>,
  crit: ReadonlySet<string>,
): Record<WireLook, string> => {
  const paths = { plain: '', crit: '', live: '' }
  for (const w of wires) paths[live.has(w.to) ? 'live' : joins(w, crit) ? 'crit' : 'plain'] += w.path
  return paths
}

/** The links between the boxes of a chain as one path. */
export const chainPath = (wires: readonly Wire[], chain: ReadonlySet<string>): string =>
  wires
    .filter((w) => joins(w, chain))
    .map((w) => w.path)
    .join('')
