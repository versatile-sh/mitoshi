import { asRecord, list, num, str, texts } from '../../model/read'
import { kindLabel } from '../diagnosis/derive'
import type { FailureKind } from '../diagnosis/types'

/** One reason that runs fail; `repo` is empty when repositories share it. Title, test, file and message come from CI and are untrusted text. */
export type Cause = {
  kind: FailureKind
  repo: string
  tool: string
  title: string
  test: string
  file: string
  message: string
  hint: string
}

export type FailedJob = { name: string; step: string; timedOut: boolean }

/** `cause` is a place in the causes of the report; `flaky` means the same commit also passed. */
export type CauseHit = { cause: number; jobs: string[]; flaky: boolean }

export type ReportRun = {
  repo: string
  id: number
  attempt: number
  read: boolean
  jobs: FailedJob[]
  hits: CauseHit[]
}

/** The answer of `GET /api/failures`: `reading` runs are on their way from GitHub, `pending` ones from the store. */
export type FailuresReport = { causes: Cause[]; runs: ReportRun[]; reading: number; pending: number }

const isKind = (v: string): v is FailureKind => Object.hasOwn(kindLabel, v)

const readCause = (v: Record<string, unknown>): Cause => {
  const kind = str(v['kind'])
  return {
    kind: isKind(kind) ? kind : 'unknown',
    repo: str(v['repo']),
    tool: str(v['tool']),
    title: str(v['title']),
    test: str(v['test']),
    file: str(v['file']),
    message: str(v['message']),
    hint: str(v['hint']),
  }
}

/** Reads the answer of the server; a hit that points at no cause is left out. */
export const readFailures = (body: unknown): FailuresReport => {
  const r = asRecord(body)
  const causes = list(r['causes']).map(readCause)
  const coverage = asRecord(r['coverage'])
  return {
    causes,
    runs: list(r['runs']).map((v) => ({
      repo: str(v['repo']),
      id: num(v['id']),
      attempt: num(v['attempt']),
      read: v['read'] === true,
      jobs: list(v['jobs']).map((j) => ({
        name: str(j['name']),
        step: str(j['step']),
        timedOut: j['timed_out'] === true,
      })),
      hits: list(v['hits'])
        .map((h) => ({ cause: num(h['cause'], -1), jobs: texts(h['jobs']), flaky: h['flaky'] === true }))
        .filter((h) => causes[h.cause] !== undefined),
    })),
    reading: num(coverage['reading']),
    pending: num(coverage['pending']),
  }
}
