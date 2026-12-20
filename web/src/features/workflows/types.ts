import { isRecord } from '../../lib/record'
import { str } from '../../model/read'

/** A workflow GitHub registers on the repository, as `GET /api/repo/workflows` serves it. */
export type RepoWorkflow = { id: number; name: string; path: string; state: string; disabled: boolean }

/** Reads the workflow list, dropping any item that is not a workflow. */
export const readRepoWorkflows = (body: unknown): RepoWorkflow[] =>
  Array.isArray(body)
    ? body.flatMap((item: unknown): RepoWorkflow[] => {
        if (!isRecord(item)) return []
        const name = str(item['name'])
        const path = str(item['path'])
        if (name === '' && path === '') return []
        const id = typeof item['id'] === 'number' ? item['id'] : 0
        const state = str(item['state']) || 'active'
        return [{ id, name: name || path, path, state, disabled: item['disabled'] === true }]
      })
    : []
