import { api, type RunKey } from '../../api/api'
import { safeHref } from '../../lib/safeHref'
import type { Freshness } from '../../model/types'
import type { Annotation } from '../diagnosis/types'

/** One artifact of a run, as the provider lists it; the bytes are never served here. */
export type RunArtifact = {
  id: number
  name: string
  size_bytes: number
  expired: boolean
  created_at?: string
  expires_at?: string
}

/** `GET /api/run/artifacts`: `url` is the list of the artifacts on the page of the run at GitHub. */
export type RunArtifacts = Freshness & { url?: string; artifacts: RunArtifact[]; truncated: boolean }

/** The page of GitHub that downloads one artifact, for a person who is signed in there; `list` is the page with all of them. */
export const downloadUrl = (list: string | undefined, id: number): string | undefined =>
  safeHref(list?.replace(/#.*$/, `/artifacts/${id}`))

/** The annotations of one job. */
export type JobAnnotations = { job_id: number; count: number; annotations: Annotation[] }

/** `GET /api/run/annotations`: the jobs that have any, and whether a cap cut the read. */
export type RunAnnotations = Freshness & { jobs: JobAnnotations[]; truncated: boolean }

export const runExtrasApi = api.injectEndpoints({
  endpoints: (b) => ({
    runArtifacts: b.query<RunArtifacts, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/artifacts', params: { repo, id, attempt } }),
    }),
    runAnnotations: b.query<RunAnnotations, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/annotations', params: { repo, id, attempt } }),
    }),
  }),
})

export const { useRunArtifactsQuery, useRunAnnotationsQuery } = runExtrasApi

/** The annotations of one job, none when the read has not finished or the job has none. */
export const notesOf = (data: RunAnnotations | undefined, job: number): JobAnnotations | undefined =>
  data?.jobs.find((j) => j.job_id === job)
