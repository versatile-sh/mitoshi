import { isRecord } from '../../lib/record'

export type ActionPath =
  | 'github/runs/rerun'
  | 'github/runs/rerun-failed'
  | 'github/runs/cancel'
  | 'github/workflows/dispatch'
  | 'github/pr/approve'
  | 'github/pr/merge'

export type ActionBody = Record<string, unknown>

export type ActionResult = { ok: boolean; action: string; repo: string; target: string; merged?: boolean }

export type MergeMethod = 'merge' | 'squash' | 'rebase'

export type Capabilities = {
  enabled: boolean
  allowed: boolean
  approve?: boolean
  can_merge?: boolean
  reason?: string
  merge_methods?: MergeMethod[]
}

/** What the person is told once an action settles. */
export type ActionStatus =
  | { kind: 'done'; message: string }
  | { kind: 'error'; message: string }
  | { kind: 'demo'; message: string }

const METHODS: MergeMethod[] = ['merge', 'squash', 'rebase']

/** Reads the body of `GET /api/github/actions`, keeping only the merge methods it knows. */
export const readCapabilities = (body: unknown): Capabilities => {
  if (!isRecord(body) || typeof body['enabled'] !== 'boolean' || typeof body['allowed'] !== 'boolean')
    return { enabled: false, allowed: false }
  const listed = body['merge_methods']
  const methods = Array.isArray(listed) ? METHODS.filter((m) => listed.includes(m)) : undefined
  return {
    enabled: body['enabled'],
    allowed: body['allowed'],
    ...(typeof body['approve'] === 'boolean' ? { approve: body['approve'] } : {}),
    ...(typeof body['can_merge'] === 'boolean' ? { can_merge: body['can_merge'] } : {}),
    ...(typeof body['reason'] === 'string' ? { reason: body['reason'] } : {}),
    ...(methods ? { merge_methods: methods } : {}),
  }
}
