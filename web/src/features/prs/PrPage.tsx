import { Suspense, type ReactNode } from 'react'
import { go as navigate } from '../../app/navigate'
import { PrPipeline } from '../../app/pages'
import { useOpenPull } from '../../app/refresh'
import { href } from '../../app/route'
import { useMedia } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import {
  Cell,
  ErrorState,
  HeadBar,
  LinkButton,
  PageBars,
  SectionTabs,
  sectionOf,
  Skeleton,
  type TabSection,
} from '../../ui'
import { tabIds } from '../../ui/Tabs'
import { PrActions } from '../actions/PrActions'
import { usePullTests } from '../e2e/compareApi'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { repoValues } from '../extensions/read'
import { usePullInterface } from '../interface/interfaceApi'
import { STACKED } from '../run/Detail'
import { usePrContextQuery, usePrQuery } from './api'
import { goesOn } from './derive'
import { useHead } from './head'
import {
  isPipelineTab,
  lastPipelineTab,
  pipelineViews,
  rememberPipelineTab,
  type PipelineTab,
  type PrRoute,
} from './pipeline'
import { PrFiles } from './PrFiles'
import { PrHead } from './PrHead'
import { PrOverview, PrOverviewSkeleton } from './PrOverview'
import { PrTests } from './PrTests'
import { useTabsAhead } from './tabsAhead'
import { testsSum } from './tests'
import type { PrContext, PrSummary } from './types'
import { verdictOf } from './verdict'
import '../run/parts.css'
import './prs.css'

const UNAVAILABLE: PrContext = { available: false, closing: [], reviews: [], labels: [] }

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

type PrView = 'overview' | PipelineTab | 'tests' | 'files'

const viewOf = (tab: PrRoute['tab']): PrView => tab ?? 'overview'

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
  { value: 'tests', label: 'Tests' },
  { value: 'files', label: 'Files', ...(files === undefined ? {} : { count: files }) },
]

/** The address of a tab; the two pictures of the pipeline show the same run and the same job. */
const tabRoute = (route: PrRoute, view: PrView): PrRoute => {
  if (isPipelineTab(view) && isPipelineTab(route.tab)) return { ...route, tab: view }
  const { repo, number } = route
  return { name: 'pr', repo, number, ...(view === 'overview' ? {} : { tab: view }) }
}

/** A pull request: whether it can merge and why, its checks and what it is about, then its pipeline, its tests and the files it changes, each in a tab. */
export const PrPage = ({ route }: { route: PrRoute }) => {
  const { repo, number } = route
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isError, error, refetch } = usePrQuery({ repo, number })
  const ctx = usePrContextQuery({ repo, number })
  const tests = usePullTests({ repo, number })
  const ui = usePullInterface({ repo, number })
  const context: PrContext | undefined = ctx.data ?? (ctx.isError ? UNAVAILABLE : undefined)
  const head = useHead({ repo, number }, data, context)
  useOpenPull(repo, data !== undefined && goesOn(data))
  const aim = useTabsAhead(data?.pr)
  const narrow = useMedia(STACKED)
  const view = viewOf(route.tab)
  const sections = tabsOf(view, data?.runs.length, context?.changed_files, narrow)
  const ids = tabIds(BASE, sectionOf(sections, view))
  const onTab = (v: PrView) => {
    if (isPipelineTab(v)) rememberPipelineTab(v)
    navigate(href(tabRoute(route, v)))
  }
  const verdict = head && verdictOf(head.detail.pr, context, Boolean(head.silent))
  const pr = head?.detail.pr
  return (
    <main className="page pr-page">
      <PageBars>
        {pr && verdict ? <PrHead pr={pr} verdict={verdict} /> : <HeadBar title={`#${number}`} facts={null} />}
        <SectionTabs
          label="Pull request sections"
          base={BASE}
          value={view}
          sections={sections}
          onChange={onTab}
          onAim={aim}
          short
          tools={
            pr && (
              <PrHeaderActions pr={pr}>{pr.state === 'open' ? <PrActions pr={pr} /> : null}</PrHeaderActions>
            )
          }
        />
      </PageBars>
      <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="page-body" key={ids.panel}>
        {view === 'overview' ? (
          head && verdict ? (
            <PrOverview
              data={head.detail}
              verdict={verdict}
              silent={head.silent ?? null}
              followed={head.followed}
              context={context}
              tests={testsSum(tests.currentData, tests.isError && !tests.reading)}
              now={now}
            />
          ) : (
            <PrOverviewSkeleton error={isError ? error : null} onRetry={() => void refetch()} />
          )
        ) : view === 'tests' ? (
          <PrTests answer={tests} ui={ui} now={now} />
        ) : !pr ? (
          <Cell
            id={view === 'files' ? 'pr-files' : 'pr-runs'}
            size="fill"
            title={view === 'files' ? 'Files changed' : 'Runs'}
          >
            {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : <Skeleton lines={8} />}
          </Cell>
        ) : view === 'files' ? (
          <PrFiles pr={pr} />
        ) : (
          <Suspense
            fallback={
              <Cell id="pr-runs" size="fill" title="Runs">
                <Skeleton lines={8} />
              </Cell>
            }
          >
            <PrPipeline pr={pr} context={context} route={route} now={now} />
          </Suspense>
        )}
      </div>
    </main>
  )
}
