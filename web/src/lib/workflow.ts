import { plural } from './format'

/** The name all updates of Dependabot go by. */
export const DEPENDABOT = 'Dependabot'

const UPDATE = /^([a-z][a-z_]*) in (.+?)(?: for (.+))? - Update #\d+$/

const NUMBER = / - Update #\d+$/

const SYSTEMS: Record<string, string> = {
  npm_and_yarn: 'npm',
  go_modules: 'Go modules',
  github_actions: 'GitHub Actions',
}

/** The workflow a run belongs to. Dependabot names each of its runs after the update, so they all go under its own name. */
export const workflowOf = (name: string): string => (UPDATE.test(name) ? DEPENDABOT : name)

/** An update of Dependabot: the package system, and in words what it looks at. */
export type Update = { system: string; text: string }

const placeOf = (folders: string): string => {
  const [first = '', ...rest] = folders.split(', ')
  const place = first === '/.' ? '/' : first
  return rest.length === 0 ? place : `${place} and ${plural(rest.length, 'more folder')}`
}

/** Reads the name GitHub gives an update of Dependabot; `null` for every other name. */
export const updateOf = (name: string | undefined): Update | null => {
  const [, id, folders, packages] = UPDATE.exec(name ?? '') ?? []
  if (id === undefined || folders === undefined) return null
  const system = SYSTEMS[id] ?? id.replaceAll('_', ' ')
  return { system, text: `${system} in ${placeOf(folders)}${packages ? ` for ${packages}` : ''}` }
}

/** What a later run must share with this one to say how it stands now: the workflow, and for an update of Dependabot the thing it updates. */
export const streamOf = (r: { workflow: string; title?: string | undefined }): string =>
  ((r.workflow === DEPENDABOT ? r.title : undefined) ?? r.workflow).replace(NUMBER, '')

/** The one workflow to ask the server for. It knows the updates of Dependabot only one by one, so it is not asked for them all. */
export const askedWorkflow = (picked: readonly string[]): string | undefined =>
  picked.length === 1 && picked[0] !== DEPENDABOT ? picked[0] : undefined

/** Puts what names a workflow under the one it belongs to; the same object when the name is right already. */
export const underWorkflow = <T extends { workflow: string }>(item: T): T => {
  const workflow = workflowOf(item.workflow)
  return workflow === item.workflow ? item : { ...item, workflow }
}
