import { shortSha } from './format'
import { updateOf, workflowOf } from './workflow'

/** The fields a run is named from; `number` is absent on runs stored before it was recorded. */
export type RunNamed = { title?: string | undefined; workflow: string; number?: number | undefined }

export type RunMetaSource = {
  branch?: string | undefined
  sha?: string | undefined
  actor?: string | undefined
}

const workflowLabel = (r: RunNamed): string => {
  const workflow = workflowOf(r.workflow)
  return r.number ? `${workflow} #${r.number}` : workflow
}

/** What GitHub calls a run: its display title, else the workflow and its run number. A title that only repeats the workflow gives way to the number, and an update of Dependabot is told in words. */
export const runName = (r: RunNamed): string => {
  const title = r.title?.trim()
  const update = updateOf(title || r.workflow)
  if (update) return update.text
  return title && title !== r.workflow ? title : workflowLabel(r)
}

/** The workflow and run number to show beside the name, or null when the name already says it. */
export const runWorkflowLine = (r: RunNamed): string | null => {
  const label = workflowLabel(r)
  return runName(r) === label ? null : label
}

/** The branch, short commit and actor of a run, in that order, without the ones it lacks. */
export const runMeta = (r: RunMetaSource): string[] =>
  [r.branch, shortSha(r.sha), r.actor].filter((part): part is string => Boolean(part))

/** How a run known only by its numeric id is labelled: always as an id, never as a run number. */
export const runIdLabel = (id: number): string => `id ${id}`
