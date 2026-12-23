const GROUP = 'Dependabot · '

const UPDATE = /^([a-z][a-z_]*) in .+ - Update #\d+$/

const SYSTEMS: Record<string, string> = {
  npm_and_yarn: 'npm',
  go_modules: 'Go modules',
  github_actions: 'GitHub Actions',
}

/** The workflow a run belongs to. Dependabot names each of its runs after the update, so they go under its name and the package system. */
export const workflowOf = (name: string): string => {
  const system = UPDATE.exec(name)?.[1]
  return system === undefined ? name : GROUP + (SYSTEMS[system] ?? system.replaceAll('_', ' '))
}

/** Whether a name stands for the updates of Dependabot. */
export const isUpdates = (workflow: string): boolean => workflow.startsWith(GROUP)

/** The one workflow to ask the server for. It knows the updates of Dependabot only one by one, so it is not asked for them all. */
export const askedWorkflow = (picked: readonly string[]): string | undefined =>
  picked.length === 1 && !picked.some(isUpdates) ? picked[0] : undefined

/** Puts what names a workflow under the one it belongs to; the same object when the name is right already. */
export const underWorkflow = <T extends { workflow: string }>(item: T): T => {
  const workflow = workflowOf(item.workflow)
  return workflow === item.workflow ? item : { ...item, workflow }
}
