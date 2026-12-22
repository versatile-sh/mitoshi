import { go } from '../../app/navigate'
import { focusIn, href, type E2ETab } from '../../app/route'
import { Page, SectionTabs, sectionOf, tabIds, type TabSection } from '../../ui'
import '../bounded.css'
import { NoFollowedRepos } from '../onboarding/empty'
import { RepoChip, useFollowedRepos } from './ChipPicker'
import { useE2EFleet } from './e2eApi'
import './e2e.css'
import { ErrorsList, ErrorTests } from './ErrorsList'
import { ResultFilters, type ResultsRoute } from './ResultFilters'
import { FilesList, fileWords, RunsList, SuitesList, TestsList } from './ResultLists'
import { ResultsOverview } from './ResultsOverview'
import { capital } from './stacks'
import { TestHistory } from './TestHistory'
import type { Framework } from './types'

const BASE = 'e2e'

const sectionsFor = (tools: readonly Framework[]): TabSection<E2ETab>[] => [
  { value: 'overview', label: 'Overview' },
  { value: 'suites', label: 'Suites' },
  { value: 'runs', label: 'Runs' },
  { value: 'specs', label: capital(fileWords(tools).units) },
  {
    value: 'tests',
    label: 'Tests',
    views: [
      { value: 'tests', label: 'Failing' },
      { value: 'flaky', label: 'Flaky' },
      { value: 'slowest', label: 'Slowest' },
    ],
  },
  { value: 'errors', label: 'Errors' },
]

const Body = ({ route, tab, tools }: { route: ResultsRoute; tab: E2ETab; tools: readonly Framework[] }) => {
  switch (tab) {
    case 'overview':
      return <ResultsOverview route={route} />
    case 'suites':
      return <SuitesList route={route} />
    case 'runs':
      return <RunsList route={route} />
    case 'specs':
      return <FilesList route={route} tools={tools} />
    case 'errors':
      return route.repo && route.error ? (
        <ErrorTests route={route} repo={route.repo} error={route.error} />
      ) : (
        <ErrorsList route={route} />
      )
    default:
      return <TestsList route={route} tab={tab} />
  }
}

const Results = ({ route }: { route: ResultsRoute }) => {
  const repo = route.repo ?? ''
  const tab = route.tab ?? 'overview'
  const { repos, none } = useFollowedRepos()
  const facets = useE2EFleet(repo, route).query.data?.pages[0]?.facets
  const tools = route.framework ? [route.framework] : (facets?.frameworks ?? [])
  const sections = sectionsFor(tools)
  const ids = tabIds(BASE, sectionOf(sections, tab))
  const open = (next: { repo: string; tab: E2ETab }) =>
    go(
      href({
        name: 'e2e',
        ...(next.repo ? { repo: next.repo } : {}),
        tab: next.tab,
        ...focusIn(next.tab, next.repo || undefined, {
          ...route,
          error: '',
          ...(next.repo === repo ? {} : { spec: '' }),
        }),
      }),
    )
  if (none)
    return (
      <Page title="Test results" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="Test results"
      subtitle="What fails, what is flaky and what is slow in the test suites of the followed repositories, in every stack."
      width="wide"
      actions={<RepoChip repos={repos} value={repo} onSelect={(v) => open({ repo: v, tab })} />}
    >
      <div className="page-body fill-host">
        <SectionTabs
          label="Sections of the test results"
          base={BASE}
          value={tab}
          sections={sections}
          onChange={(t) => open({ repo, tab: t })}
        />
        <ResultFilters route={route} facets={facets} />
        <div
          className="e2e-tab fill-host"
          role="tabpanel"
          id={ids.panel}
          aria-labelledby={ids.tab}
          key={`${tab}/${route.error ?? ''}`}
        >
          <Body route={route} tab={tab} tools={tools} />
        </div>
      </div>
    </Page>
  )
}

/** The results of every test stack over time for the followed repositories or the one picked here, and the history of one test; it never opens a repository by itself. */
export const E2EPage = ({ route }: { route: ResultsRoute }) =>
  route.repo && route.test ? <TestHistory repo={route.repo} test={route.test} /> : <Results route={route} />
