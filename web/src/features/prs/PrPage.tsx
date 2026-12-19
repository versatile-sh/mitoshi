import type { Route } from '../../app/route'
import { relative, shortSha } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Cell, Chip, ErrorState, Icon, LinkButton, Page, RollupBar, Skeleton, Tip } from '../../ui'
import { usePrQuery } from './api'
import { rollupParts, rollupSummary, rollupText, statCells, workflowTree } from './derive'
import { PrFailing, PrFindings } from './PrAside'
import { PrStateBadge } from './PrBits'
import { PrStats, PrStatsSkeleton } from './PrStats'
import { PrWorkflows } from './PrWorkflows'
import type { PrSummary } from './types'
import '../run/parts.css'
import './prs.css'

type PrRoute = Extract<Route, { name: 'pr' }>

const Subtitle = ({ pr, now }: { pr: PrSummary; now: number }) => (
  <span className="row-meta">
    <PrStateBadge pr={pr} />
    <span>{pr.author}</span>
    <Chip icon="branch">
      {pr.branch}
      <Icon name="arrow-right" size={12} />
      {pr.base}
    </Chip>
    <Chip icon="commit">{shortSha(pr.head_sha)}</Chip>
    <span>updated {relative(pr.updated_at, now)}</span>
    <Tip tip={rollupSummary(pr.checks)}>
      <span className="pr-sub-rollup">
        <span className="mono">
          {pr.checks.total === 0 ? 'no checks' : `${rollupText(pr.checks)} checks`}
        </span>
        {pr.checks.total === 0 ? null : (
          <span className="pr-sub-bar">
            <RollupBar segments={rollupParts(pr.checks)} label={rollupSummary(pr.checks)} />
          </span>
        )}
      </span>
    </Tip>
  </span>
)

const Pending = ({ route, error, onRetry }: { route: PrRoute; error: unknown; onRetry: () => void }) => (
  <Page title={`Pull request #${route.number}`} subtitle={<span className="mono">{route.repo}</span>}>
    <PrStatsSkeleton />
    <div className="pr-board">
      <Cell
        id="pr-workflows"
        size="flow"
        reason="The workflows are the content of this page, which scrolls."
        title="Workflows"
      >
        {error ? <ErrorState error={error} onRetry={onRetry} /> : <Skeleton lines={8} />}
      </Cell>
      <div className="pr-aside">
        <Cell id="pr-findings" size="s" title="Top findings">
          <Skeleton lines={4} />
        </Cell>
        <Cell id="pr-failing" size="s" title="Failing checks">
          <Skeleton lines={3} />
        </Cell>
      </div>
    </div>
  </Page>
)

export const PrPage = ({ route }: { route: PrRoute }) => {
  const now = useNow()
  const { data, isLoading, isError, error, refetch } = usePrQuery({ repo: route.repo, number: route.number })

  if (isLoading || !data)
    return <Pending route={route} error={isError ? error : null} onRetry={() => void refetch()} />

  const { pr } = data
  const nodes = workflowTree(data)
  const jobCount = nodes.reduce((n, w) => n + w.jobsTotal, 0)
  return (
    <Page
      title={pr.title}
      subtitle={<Subtitle pr={pr} now={now} />}
      actions={
        <LinkButton href={pr.url} icon="external" external label="Open the pull request on the provider">
          Open on provider
        </LinkButton>
      }
    >
      <PrStats cells={statCells(data)} />
      <div className="pr-board">
        <Cell
          id="pr-workflows"
          size="flow"
          reason="The workflows are the content of this page, which scrolls."
          title="Workflows"
          meta={nodes.length > 0 ? `${nodes.length} runs · ${jobCount} jobs` : undefined}
        >
          <PrWorkflows nodes={nodes} repo={pr.repo} />
        </Cell>
        <div className="pr-aside">
          <Cell id="pr-findings" size="s" title="Top findings">
            <PrFindings detail={data} />
          </Cell>
          <Cell id="pr-failing" size="s" title="Failing checks">
            <PrFailing detail={data} />
          </Cell>
        </div>
      </div>
    </Page>
  )
}
