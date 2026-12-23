import { place, replacePlace } from '../../app/address'
import { href, parseRoute } from '../../app/route'
import { isFailed, type Lane } from './derive'

export type Groups = { open: string[]; shut: string[] }

const NONE: Groups = { open: [], shut: [] }

/** The shard groups the address forces open or closed; empty on any other page. */
export const groupsOf = (hash: string): Groups => {
  const r = parseRoute(hash)
  return r.name === 'run' ? { open: r.open ?? [], shut: r.shut ?? [] } : NONE
}

/** The address with its shard group overrides replaced and every other part of the run route kept. */
export const groupsPlace = (hash: string, groups: Groups): string => {
  const r = parseRoute(hash)
  if (r.name !== 'run') return hash
  return href({
    name: 'run',
    repo: r.repo,
    id: r.id,
    attempt: r.attempt,
    ...(r.tab ? { tab: r.tab } : {}),
    ...(r.job ? { job: r.job } : {}),
    ...(r.step ? { step: r.step } : {}),
    ...(r.line ? { line: r.line } : {}),
    ...(r.pane ? { pane: r.pane } : {}),
    ...(groups.open.length ? { open: groups.open } : {}),
    ...(groups.shut.length ? { shut: groups.shut } : {}),
  })
}

export const writeGroups = (groups: Groups): void => replacePlace(groupsPlace(place(), groups))

/** Opens a closed group in the address, or closes an open one. */
export const flipInAddress = (key: string, wasOpen: boolean): void =>
  writeGroups(flipGroup(groupsOf(place()), key, wasOpen))

/** A matrix group is open when forced open, or when it holds the selected or a failed job, unless forced shut. */
export const groupOpen = (groups: Groups, lane: Lane, selected: number | null): boolean =>
  groups.shut.includes(lane.key)
    ? false
    : groups.open.includes(lane.key) || lane.jobs.some((j) => j.id === selected) || lane.jobs.some(isFailed)

/** The overrides that keep the group of the `selected` job open, so that the list stays as it is when another job is picked. */
export const keptOpen = (groups: Groups, all: readonly Lane[], selected: number | null): Groups => {
  const lane = all.find((l) => l.jobs.length > 1 && l.jobs.some((j) => j.id === selected))
  if (!lane || !groupOpen(groups, lane, selected) || groupOpen(groups, lane, null)) return groups
  return { ...groups, open: [...groups.open, lane.key] }
}

/** The overrides after the reader flips one group away from its current state. */
export const flipGroup = (groups: Groups, key: string, wasOpen: boolean): Groups => {
  const rest = {
    open: groups.open.filter((k) => k !== key),
    shut: groups.shut.filter((k) => k !== key),
  }
  return wasOpen ? { ...rest, shut: [...rest.shut, key] } : { ...rest, open: [...rest.open, key] }
}
