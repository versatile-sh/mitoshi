import { Suspense, type ReactNode } from 'react'
import { go as navigate } from '../../app/navigate'
import { PrPipeline } from '../../app/pages'
import { useOpenPull } from '../../app/refresh'
import { href } from '../../app/route'
import type { RunSummary } from '../../model/types'
import { relative, shortSha } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { useMedia } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import {
  Cell,
  Chip,
  ErrorState,
  Icon,
  LinkButton,
  Note,
  Page,
  RollupBar,
  SectionTabs,
  sectionOf,
  Skeleton,
  Tip,
  type TabSection,
} from '../../ui'
import { tabIds } from '../../ui/Tabs'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { repoValues } from '../extensions/read'
import { usePrContextQuery, usePrQuery } from './api'
import { baseDelta, openToGreen } from './baseline'
import {
  figuresOf,
  goesOn,
  rollupParts,
  rollupSummary,
  rollupText,
  treeSummary,
  workflowTree,
} from './derive'
import { PrActions } from '../actions/PrActions'
import { usePullTests } from '../e2e/compareApi'
import { type SilentHead, useHead } from './head'
import { usePullInterface } from '../interface/interfaceApi'
import { STACKED } from '../run/Detail'
import { canParseHtml, HtmlBody } from './HtmlBody'
import { PrBody } from './PrBody'
import { PrFindings } from './PrAside'
import { PrFacts } from './PrFacts'
import { PrFiles } from './PrFiles'
import { PrStateBadge } from './PrBits'
import {
  isPipelineTab,
  lastPipelineTab,
  pipelineViews,
  rememberPipelineTab,
  type PipelineTab,
  type PrRoute,
} from './pipeline'
import { PrStats, PrStatsSkeleton } from './PrStats'
import { PrTests, type PrTestsProps } from './PrTests'
import { PrVerdict, PrVerdictSkeleton } from './PrVerdict'
import { PrWorkflows } from './PrWorkflows'
import { useTabsAhead } from './tabsAhead'
import type { PrContext, PrDetail, PrSummary } from './types'
import { checksCondition, verdictOf } from './verdict'
import '../run/parts.css'
import './prs.css'

const UNAVAILABLE: PrContext = { available: false, closing: [], reviews: [], labels: [] }

type HeadProps = { pr: PrSummary; silent: SilentHead | null | undefined }

const HeadChecks = ({ pr, silent }: HeadProps) => {
  const { checks } = pr
  const none = checks.total === 0
  return (
    <Tip tip={silent ? checksCondition(checks, true).text : rollupSummary(checks)}>
      <span className="pr-sub-rollup">
        <span className="mono">
          {silent ? 'no CI run' : none ? 'no checks' : `${rollupText(checks)} checks`}
        </span>
        {none || silent !== null ? null : (
          <span className="pr-sub-bar">
            <RollupBar segments={rollupParts(checks)} label={rollupSummary(checks)} />
          </span>
        )}
      </span>
    </Tip>
  )
}

const Subtitle = ({ pr, silent, now }: HeadProps & { now: number }) => (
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
    <HeadChecks pr={pr} silent={silent} />
  </span>
)

/** What can be done with a pull request, at the end of its tabs: actions passed as children (review, merge) come first, the GitHub link last. */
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

type PrView = 'overview' | PipelineTab | 'files'

const viewOf = (tab: PrRoute['tab']): PrView => (isPipelineTab(tab) || tab === 'files' ? tab : 'overview')

const tabsOf = (
  view: PrView,
  runs: number | undefined,
  files: number | undefined,
  narrow: boolean,
): TabSection<PrView>[] => [
  { value: 'overview', label: 'Overview' },
  {
    value: isPipelineTab(view) ? view : lastPipelineTab(),
    label: 'Pipeline',
    ...(runs ? { count: runs } : {}),
    ...(narrow ? {} : { views: pipelineViews }),
  },
  { value: 'files', label: 'Files changed', ...(files === undefined ? {} : { count: files }) },
]

/** The address of a tab; the two pictures of the pipeline show the same run and the same job. */
const tabRoute = (route: PrRoute, view: PrView): PrRoute => {
  if (isPipelineTab(view) && isPipelineTab(route.tab)) return { ...route, tab: view }
  const { repo, number } = route
  return { name: 'pr', repo, number, ...(view === 'overview' ? {} : { tab: view }) }
}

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
  silent: SilentHead | null
  followed: RunSummary[] | undefined
  context: PrContext | undefined
  tests: PrTestsProps['answer']
  ui: PrTestsProps['ui']
  now: number
}

const Overview = ({ data, silent, followed, context, tests, ui, now }: OverviewProps) => {
  const { pr } = data
  const delta = followed ? baseDelta(data, followed) : null
  const deltas = new Map((delta?.workflows ?? []).map((w) => [w.workflow.toLowerCase(), w]))
  const nodes = workflowTree(data)
  const placed = (tests.currentData !== undefined || tests.isError) && ui !== undefined
  return (
    <>
      <PrVerdict verdict={verdictOf(pr, context, silent !== null)} detail={data} />
      {silent ? null : <PrStats figures={figuresOf(data)} delta={delta} />}
      <Board
        main={
          <>
            <Cell
              id="pr-workflows"
              size="flow"
              reason={WORKFLOWS_REASON}
              title="Workflows"
              meta={treeSummary(nodes)}
              info="The workflow runs on the latest commit, failing and running jobs first. Open pipeline shows the jobs of a run on a time axis, and a job opens on its run's Timeline, selected."
            >
              <PrWorkflows nodes={nodes} pr={pr} now={now} silent={silent} deltas={deltas} />
            </Cell>
            <PrTests answer={tests} ui={ui} now={now} />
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
                greenIn={silent ? null : openToGreen(data, context?.created_at)}
                silent={silent !== null}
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
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isLoading, isError, error, refetch } = usePrQuery({ repo: route.repo, number: route.number })
  const ctx = usePrContextQuery({ repo: route.repo, number: route.number })
  const tests = usePullTests({ repo: route.repo, number: route.number })
  const ui = usePullInterface({ repo: route.repo, number: route.number })
  const context: PrContext | undefined = ctx.data ?? (ctx.isError ? UNAVAILABLE : undefined)
  const head = useHead({ repo: route.repo, number: route.number }, data, context)
  useOpenPull(route.repo, data !== undefined && goesOn(data))
  const aim = useTabsAhead(data?.pr)
  const narrow = useMedia(STACKED)
  const view = viewOf(route.tab)
  const sections = tabsOf(view, data?.runs.length, context?.changed_files, narrow)
  const ids = tabIds(BASE, sectionOf(sections, view))
  const onTab = (v: PrView) => {
    if (isPipelineTab(v)) rememberPipelineTab(v)
    navigate(href(tabRoute(route, v)))
  }
  const tabs = (
    <SectionTabs
      label="Pull request sections"
      base={BASE}
      value={view}
      sections={sections}
      onChange={onTab}
      onAim={aim}
      short
      tools={
        data && (
          <PrHeaderActions pr={data.pr}>
            <PrActions pr={data.pr} />
          </PrHeaderActions>
        )
      }
    />
  )

  if (isLoading || !data || !head)
    return (
      <Page
        title={`Pull request #${route.number}`}
        subtitle={<span className="mono">{route.repo}</span>}
        className="pr-page"
      >
        {tabs}
        <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="page-body" key={ids.panel}>
          {view !== 'overview' ? (
            <Cell
              id={view === 'files' ? 'pr-files' : 'pr-runs'}
              size="fill"
              title={view === 'files' ? 'Files changed' : 'Runs'}
            >
              {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : <Skeleton lines={8} />}
            </Cell>
          ) : (
            <OverviewSkeleton error={isError ? error : null} onRetry={() => void refetch()} />
          )}
        </div>
      </Page>
    )

  const { pr } = data
  return (
    <Page title={pr.title} subtitle={<Subtitle pr={pr} silent={head.silent} now={now} />} className="pr-page">
      {tabs}
      <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="page-body" key={ids.panel}>
        {view === 'files' ? (
          <PrFiles pr={pr} />
        ) : isPipelineTab(view) ? (
          <Suspense
            fallback={
              <Cell id="pr-runs" size="fill" title="Runs">
                <Skeleton lines={8} />
              </Cell>
            }
          >
            <PrPipeline pr={pr} context={context} route={route} now={now} />
          </Suspense>
        ) : (
          <Overview
            data={head.detail}
            silent={head.silent ?? null}
            followed={head.followed}
            context={context}
            tests={tests}
            ui={ui}
            now={now}
          />
        )}
      </div>
    </Page>
  )
}
