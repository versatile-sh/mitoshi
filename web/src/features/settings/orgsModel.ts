import { asRecord, list, num, str, texts } from '../../model/read'

export type OrgOwner = { login: string; repos: number }

export type OrgsDoc = {
  owners: OrgOwner[]
  partial: boolean
  ownersError: string
  selected: string[]
  chosen: boolean
  version: number
  persisted: boolean
  pinned: boolean
  pinnedReason: string
}

export type OrgsPut = { version: number; owners: string[] }

/** Reads `GET /api/settings/orgs`; null when the server does not offer it. */
export const readOrgsDoc = (body: unknown): OrgsDoc | null => {
  const v = asRecord(body)
  if (Object.keys(v).length === 0) return null
  return {
    owners: list(v['owners']).map((o) => ({ login: str(o['login']), repos: num(o['repos']) })),
    partial: v['partial'] === true,
    ownersError: str(v['owners_error']),
    selected: texts(v['selected']),
    chosen: v['chosen'] === true,
    version: num(v['version']),
    persisted: v['persisted'] === true,
    pinned: v['pinned'] === true,
    pinnedReason: str(v['pinned_reason']),
  }
}

const same = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase()

/** Whether an owner is in the saved choice; an empty choice means every owner, shown as none ticked. */
export const isTicked = (selected: string[], login: string): boolean => selected.some((s) => same(s, login))

/** The choice after ticking or unticking one owner; unticking the last one goes back to every owner. */
export const toggled = (selected: string[], login: string, on: boolean): string[] =>
  on
    ? [...selected.filter((s) => !same(s, login)), login.toLowerCase()].toSorted()
    : selected.filter((s) => !same(s, login))

/** The choice that names every listed owner, what turning "show every organization" off keeps. */
export const everyOwner = (owners: OrgOwner[]): string[] =>
  owners.map((o) => o.login.toLowerCase()).toSorted()

/** Whether the first run still has to ask: more than one owner, nothing chosen, nothing fixed by the server. */
export const needsChoice = (doc: OrgsDoc | null | undefined): boolean =>
  doc !== null && doc !== undefined && !doc.pinned && !doc.chosen && doc.owners.length > 1

/** Repository count with a plus sign when the list was cut short. */
export const countLabel = (repos: number, partial: boolean): string => `${repos}${partial ? '+' : ''}`

/** How many organizations a choice adds or leaves out; going to or from every organization is one change. */
export const changedOwners = (saved: string[], next: string[]): number => {
  if (saved.length === 0 || next.length === 0) return saved.length === next.length ? 0 : 1
  return next.filter((o) => !isTicked(saved, o)).length + saved.filter((o) => !isTicked(next, o)).length
}
