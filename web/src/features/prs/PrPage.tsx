import { go as navigate } from '../../app/navigate'
import { href, type Route } from '../../app/route'
import { relative, shortSha } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Cell, Chip, ErrorState, Icon, LinkButton, Page, RollupBar, Skeleton, Tabs, Tip } from '../../ui'
import { tabIds } from '../../ui/Tabs'
import { usePrContextQuery, usePrQuery } from './api'
import { rollupParts, rollupSummary, rollupText, statCells, workflowTree } from './derive'
import { PrClosing, PrFailing, PrFindings, PrReviews } from './PrAside'
import { PrFiles } from './PrFiles'
import { PrStateBadge } from './PrBits'
import { PrStats, PrStatsSkeleton } from './PrStats'
import { PrWorkflows } from './PrWorkflows'
import type { PrDetail, PrSummary } from './types'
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
      <Cell id="pr-workflows" size="l" title="Workflows">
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

const BASE = 'pr'

type PrView = 'overview' | 'files'

const views: { value: PrView; label: string }[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'files', label: 'Files changed' },
]

const Overview = ({ data }: { data: PrDetail }) => {
  const { pr } = data
  const context = usePrContextQuery({ repo: pr.repo, number: pr.number })
  const nodes = workflowTree(data)
  const jobCount = nodes.reduce((n, w) => n + w.jobsTotal, 0)
  return (
    <>
      <PrStats cells={statCells(data)} />
      <div className="pr-board">
        <Cell
          id="pr-workflows"
          size="l"
          title="Workflows"
          meta={nodes.length > 0 ? `${nodes.length} runs · ${jobCount} jobs` : undefined}
        >
          <PrWorkflows nodes={nodes} repo={pr.repo} />
        </Cell>
        <div className="pr-aside">
          <Cell id="pr-reviews" size="s" title="Review">
            {context.data ? (
              <PrReviews context={context.data} />
            ) : context.isError ? (
              <ErrorState error={context.error} onRetry={() => void context.refetch()} />
            ) : (
              <Skeleton lines={3} />
            )}
          </Cell>
          <Cell id="pr-closing" size="s" title="Closes">
            {context.data ? (
              <PrClosing context={context.data} />
            ) : context.isError ? (
              <ErrorState error={context.error} onRetry={() => void context.refetch()} />
            ) : (
              <Skeleton lines={2} />
            )}
          </Cell>
          <Cell id="pr-findings" size="s" title="Top findings">
            <PrFindings detail={data} />
          </Cell>
          <Cell id="pr-failing" size="s" title="Failing checks">
            <PrFailing detail={data} />
          </Cell>
        </div>
      </div>
    </>
  )
}

/** Pull request workflows, measurements and actionable check outcomes, and the files it changes. */
export const PrPage = ({ route }: { route: PrRoute }) => {
  const now = useNow()
  const { data, isLoading, isError, error, refetch } = usePrQuery({ repo: route.repo, number: route.number })

  if (isLoading || !data)
    return <Pending route={route} error={isError ? error : null} onRetry={() => void refetch()} />

  const { pr } = data
  const view: PrView = route.tab ?? 'overview'
  const ids = tabIds(BASE, view)
  const onTab = (v: PrView) =>
    navigate(
      href({
        name: 'pr',
        repo: route.repo,
        number: route.number,
        ...(v === 'files' ? { tab: 'files' } : {}),
      }),
    )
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
      <Tabs label="Pull request sections" base={BASE} value={view} tabs={views} onChange={onTab} />
      <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="page-body" key={view}>
        {view === 'files' ? <PrFiles pr={pr} /> : <Overview data={data} />}
      </div>
    </Page>
  )
}
