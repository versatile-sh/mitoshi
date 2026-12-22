import { useRunQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { useFleetRuns, useRepoList } from '../fleet/api'
import { isLocalRepo } from '../fleet/derive'
import { useGithubStatusQuery } from './api'
import { useSetupState } from './setupState'
import { deriveSteps, type GithubFacts, type SampledFacts, type SetupFacts, type Step } from './steps'

export type Setup = { facts: SetupFacts; steps: Step[]; settled: boolean; recheck: () => void }

/** Collects what the API already shows about the setup and derives the checklist from it. */
export const useSetup = (): Setup => {
  const config = useConfig()
  const saved = useSetupState()
  const status = useGithubStatusQuery(undefined, { skip: config.mode !== 'local' })
  const repos = useRepoList()
  const { all, isLoading: runsLoading } = useFleetRuns()
  const newest = all.find((r) => !isLocalRepo(r.repo) && r.status === 'completed')
  const view = useRunQuery(
    { repo: newest?.repo ?? '', id: newest?.id ?? 0, attempt: newest?.attempt ?? 0 },
    { skip: !newest },
  )

  const github: GithubFacts =
    config.mode !== 'local'
      ? { kind: 'skipped' }
      : status.isLoading
        ? { kind: 'loading' }
        : status.data
          ? { kind: 'ready', status: status.data }
          : { kind: 'unknown' }

  const sampled: SampledFacts = !newest
    ? { kind: 'no-runs' }
    : view.isLoading || !view.currentData
      ? { kind: 'loading', repo: newest.repo }
      : view.currentData.has_samples
        ? { kind: 'sampled', repo: newest.repo }
        : { kind: 'unsampled', repo: newest.repo }

  const facts: SetupFacts = {
    mode: config.mode,
    github,
    signedIn: Boolean(config.user) && (config.linked !== false || config.without_github === true),
    followed: repos.filter((r) => !isLocalRepo(r)),
    sampled,
    localRepos: repos.filter(isLocalRepo),
    confirmed: saved.confirmed,
  }
  const settled = !runsLoading && github.kind !== 'loading' && sampled.kind !== 'loading'
  return { facts, steps: deriveSteps(facts), settled, recheck: () => void status.refetch() }
}
