import type { ReactNode } from 'react'
import { useRunsQuery } from '../../api/api'
import { go as navigate } from '../../app/navigate'
import { href, type Route } from '../../app/route'
import { plural, relative, shortSha } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { useNow } from '../../lib/now'
import {
  Cell,
  Chip,
  ErrorState,
  Icon,
  LinkButton,
  Note,
  Page,
  RollupBar,
  Skeleton,
  Tabs,
  Tip,
} from '../../ui'
import { tabIds } from '../../ui/Tabs'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { repoValues } from '../extensions/read'
import { usePrContextQuery, usePrQuery } from './api'
import { baseDelta, openToGreen } from './baseline'
import { rollupParts, rollupSummary, rollupText, statCells, workflowTree } from './derive'
import { PrActions } from '../actions/PrActions'
import { usePullTests } from '../e2e/compareApi'
import { canParseHtml, HtmlBody } from './HtmlBody'
import { PrBody } from './PrBody'
import { PrFindings } from './PrAside'
import { PrFacts } from './PrFacts'
import { PrFiles } from './PrFiles'
import { PrStateBadge } from './PrBits'
import { PrStats, PrStatsSkeleton } from './PrStats'
import { PrTests, type PrTestsProps } from './PrTests'
import { PrVerdict, PrVerdictSkeleton } from './PrVerdict'
import { PrWorkflows } from './PrWorkflows'
import type { PrContext, PrDetail, PrSummary } from './types'
import { verdictOf } from './verdict'
import '../run/parts.css'
import './prs.css'

type PrRoute = Extract<Route, { name: 'pr' }>

const UNAVAILABLE: PrContext = { available: false, closing: [], reviews: [], labels: [] }

const Subtitle = ({ pr, now }: { pr: PrSummary; now: number }) => (
  <span className="row-meta">
    <PrStateBadge pr={pr} />
    <span className="mono">#{pr.number}</span>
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

/** The actions in the header of a pull request: actions passed as children (review, merge) come first, the GitHub link last. */
export const PrHeaderActions = ({ pr, children }: { pr: PrSummary; children?: ReactNode }) => (
  <>
    {children}
    <ExtensionLinks on="pull_request" values={{ ...repoValues(pr.repo), number: pr.number }} />
    <LinkButton href={pr.url} icon="external" external label="Open the pull request on GitHub">
      Open on GitHub
    </LinkButton>
  </>
)

const BASE = 'pr'

type PrView = 'overview' | 'files'

const tabsOf = (files: number | undefined): { value: PrView; label: string; count?: number }[] => [
  { value: 'overview', label: 'Overview' },
  { value: 'files', label: 'Files changed', ...(files === undefined ? {} : { count: files }) },
]

const WORKFLOWS_REASON =
  'The CI of the pull request is what a reviewer checks first, so it shows whole at the top: passing jobs fold behind one row and failing ones come first.'

const Board = ({ main, aside }: { main: ReactNode; aside: ReactNode }) => (
  <div className="pr-board">
    <div className="pr-main">{main}</div>
    <div className="pr-aside">{aside}</div>
  </div>
)

const OverviewSkeleton = ({ error, onRetry }: { error: unknown; onRetry: () => void }) => (
  <>
    <PrVerdictSkeleton />
    <PrStatsSkeleton />
    <Board
      main={
        <>
          <Cell id="pr-workflows" size="flow" reason={WORKFLOWS_REASON} title="Workflows">
            {error ? <ErrorState error={error} onRetry={onRetry} /> : <Skeleton lines={8} />}
          </Cell>
          <Cell id="pr-description" size="grow" body="tile" title="Description">
            <Skeleton lines={3} />
          </Cell>
        </>
      }
      aside={
        <>
          <Cell
            id="pr-details"
            title="Details"
            size="flow"
            reason="The facts are short and bounded (labels, size, timing, reviewers, closed issues) and read whole beside the workflows."
          >
            <Skeleton lines={6} />
          </Cell>
          <Cell id="pr-findings" size="grow" title="Top findings">
            <Skeleton lines={4} />
          </Cell>
        </>
      }
    />
  </>
)

const Description = ({ pr, context }: { pr: PrSummary; context: PrContext | undefined }) => {
  const onGitHub = safeHref(pr.url)
  return (
    <Cell
      id="pr-description"
      size="grow"
      body="tile"
      title="Description"
      info="The description written on the pull request. Links open on GitHub; HTML in it shows as plain text."
    >
      {context === undefined ? (
        <Skeleton lines={3} />
      ) : !context.available ? (
        <p className="muted">GitHub did not send the description of this pull request.</p>
      ) : (context.body ?? '') === '' ? (
        <p className="muted">No description provided.</p>
      ) : (
        <>
          {context.body_html && canParseHtml() ? (
            <HtmlBody html={context.body_html} />
          ) : (
            <PrBody text={context.body ?? ''} prUrl={pr.url} />
          )}
          {context.body_truncated && !context.body_html ? (
            <Note
              icon="alert"
              tone="warn"
              action={
                onGitHub ? (
                  <LinkButton
                    href={onGitHub}
                    icon="external"
                    external
                    label="Read the whole description on GitHub"
                  >
                    On GitHub
                  </LinkButton>
                ) : undefined
              }
            >
              The description is long and is cut here.
            </Note>
          ) : null}
        </>
      )}
    </Cell>
  )
}

type OverviewProps = {
  data: PrDetail
  context: PrContext | undefined
  tests: PrTestsProps['answer']
  now: number
}

const Overview = ({ data, context, tests, now }: OverviewProps) => {
  const { pr } = data
  const runs = useRunsQuery({ repo: pr.repo })
  const delta = runs.data ? baseDelta(data, runs.data) : null
  const deltas = new Map((delta?.workflows ?? []).map((w) => [w.workflow.toLowerCase(), w]))
  const nodes = workflowTree(data)
  const jobCount = nodes.reduce((n, w) => n + w.jobsTotal, 0)
  const placed = tests.currentData !== undefined || tests.isError
  return (
    <>
      <PrVerdict verdict={verdictOf(pr, context)} detail={data} />
      <PrStats cells={statCells(data)} delta={delta} repo={pr.repo} />
      <Board
        main={
          <>
            <Cell
              id="pr-workflows"
              size="flow"
              reason={WORKFLOWS_REASON}
              title="Workflows"
              meta={
                nodes.length > 0 ? `${plural(nodes.length, 'run')} · ${plural(jobCount, 'job')}` : undefined
              }
              info="The workflow runs on the latest commit, failing and running jobs first. A job opens on its run's Timeline, selected."
            >
              <PrWorkflows nodes={nodes} repo={pr.repo} base={pr.base} deltas={deltas} />
            </Cell>
            <PrTests answer={tests} now={now} />
            <Description key={String(placed)} pr={pr} context={placed ? context : undefined} />
          </>
        }
        aside={
          <>
            <Cell
              id="pr-details"
              title="Details"
              size="flow"
              reason="The facts are short and bounded (labels, size, timing, reviewers, closed issues) and read whole beside the workflows."
            >
              <PrFacts
                detail={data}
                context={context}
                greenIn={openToGreen(data, context?.created_at)}
                now={now}
              />
            </Cell>
            <Cell id="pr-findings" size="grow" title="Top findings">
              <PrFindings detail={data} />
            </Cell>
          </>
        }
      />
    </>
  )
}

/** A pull request: whether it can merge and why, its description, workflows, facts and findings, and the files it changes. */
export const PrPage = ({ route }: { route: PrRoute }) => {
  const now = useNow()
  const { data, isLoading, isError, error, refetch } = usePrQuery({ repo: route.repo, number: route.number })
  const ctx = usePrContextQuery({ repo: route.repo, number: route.number })
  const tests = usePullTests({ repo: route.repo, number: route.number })
  const context: PrContext | undefined = ctx.data ?? (ctx.isError ? UNAVAILABLE : undefined)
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
  const tabs = (
    <Tabs
      label="Pull request sections"
      base={BASE}
      value={view}
      tabs={tabsOf(context?.changed_files)}
      onChange={onTab}
    />
  )

  if (isLoading || !data)
    return (
      <Page
        title={`Pull request #${route.number}`}
        subtitle={<span className="mono">{route.repo}</span>}
        className="pr-page"
      >
        {tabs}
        <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="page-body" key={view}>
          {view === 'files' ? (
            <Cell id="pr-files" size="fill" title="Files changed">
              <Skeleton lines={8} />
            </Cell>
          ) : (
            <OverviewSkeleton error={isError ? error : null} onRetry={() => void refetch()} />
          )}
        </div>
      </Page>
    )

  const { pr } = data
  return (
    <Page
      title={pr.title}
      subtitle={<Subtitle pr={pr} now={now} />}
      actions={
        <PrHeaderActions pr={pr}>
          <PrActions pr={pr} />
        </PrHeaderActions>
      }
      className="pr-page"
    >
      {tabs}
      <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="page-body" key={view}>
        {view === 'files' ? (
          <PrFiles pr={pr} />
        ) : (
          <Overview data={data} context={context} tests={tests} now={now} />
        )}
      </div>
    </Page>
  )
}
