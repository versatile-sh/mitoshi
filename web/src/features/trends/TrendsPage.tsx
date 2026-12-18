import { useMemo } from 'react'
import { useRunsQuery } from '../../api/api'
import { useVariables } from '../../app/variables'
import { Cell, Empty, ErrorState, Page, Row, Skeleton } from '../../ui'
import { slowestPipelines } from '../fleet/derive'
import { useFleetRuns, useRepoList } from '../fleet/api'
import { TrendPanel } from '../runs/TrendPanel'
import { failureByDay, trendRepos } from './derive'
import { FailureByDay, MedianByWorkflow } from './PipelinePanels'
import '../runs/runs.css'
import './trends.css'

const REPO_LIMIT = 3

const RepoTrend = ({ repo }: { repo: string }) => {
  const { data } = useRunsQuery({ repo })
  return (
    <div className="trends-repo">
      <p className="trends-repo-name mono" title={repo}>
        {repo}
      </p>
      <TrendPanel repo={repo} runs={data ?? []} />
    </div>
  )
}

export const TrendsPage = () => {
  const vars = useVariables()
  const followed = useRepoList()
  const { runs, isLoading, isError, error, refetch } = useFleetRuns()
  const repos = trendRepos(vars.repo, followed, REPO_LIMIT)
  const stats = useMemo(() => slowestPipelines(runs, 10), [runs])
  const days = useMemo(() => failureByDay(runs), [runs])

  return (
    <Page
      title="Trends"
      subtitle="How long runs take and how often they fail, for the repositories and time range selected above."
      width="full"
    >
      <Row title="Duration" meta={repos.length ? `${repos.length} repositories` : undefined}>
        {repos.length === 0 ? (
          <Cell id="trends-duration-empty" title="Duration" data={[]}>
            <Empty title="No repository selected">
              Follow a repository or pick one in the Repository variable.
            </Empty>
          </Cell>
        ) : (
          <div className="trends-repos">
            {repos.map((r) => (
              <RepoTrend key={r} repo={r} />
            ))}
          </div>
        )}
      </Row>
      <Row title="Pipelines">
        {isError ? (
          <Cell id="trends-error" title="Pipelines">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </Cell>
        ) : isLoading ? (
          <Cell id="trends-loading" title="Pipelines" data={[]}>
            <Skeleton lines={6} />
          </Cell>
        ) : (
          <div className="trends-pipelines">
            <MedianByWorkflow stats={stats} />
            <FailureByDay days={days} />
          </div>
        )}
      </Row>
    </Page>
  )
}
