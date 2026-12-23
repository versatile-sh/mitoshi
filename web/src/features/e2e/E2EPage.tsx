import { go } from '../../app/navigate'
import { focusIn, href, type E2ETab, type TestRoute } from '../../app/route'
import { useMedia } from '../../lib/media'
import { Page, PageBars, SectionTabs, sectionOf, Segmented, tabIds, type TabSection } from '../../ui'
import '../bounded.css'
import { NoFollowedRepos } from '../onboarding/empty'
import { useNoneFollowed } from '../overview/api'
import { useE2EFleet } from './e2eApi'
import './e2e.css'
import { ErrorsList } from './ErrorsList'
import type { ResultsRoute } from './openIn'
import { ResultFilters, TestSearch } from './ResultFilters'
import { FilesList, fileWords, RunsList, SuitesList, TestsList, testViews } from './ResultLists'
import './results.css'
import { ResultsOverview } from './ResultsOverview'
import { capital } from './stacks'
import { RESULTS } from './StatList'
import { TestHistory } from './TestHistory'
import type { Framework } from './types'

const ONE_ROW = '(min-width: 90rem)'

const sectionsFor = (tools: readonly Framework[]): TabSection<E2ETab>[] => [
  { value: 'overview', label: 'Overview' },
  { value: 'suites', label: 'Suites' },
  { value: 'runs', label: 'Runs' },
  { value: 'specs', label: capital(fileWords(tools).units) },
  { value: 'tests', label: 'Tests', views: testViews },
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
      return <ErrorsList route={route} />
    default:
      return <TestsList route={route} tab={tab} />
  }
}

const Results = ({ route }: { route: ResultsRoute }) => {
  const tab = route.tab ?? 'overview'
  const none = useNoneFollowed()
  const facets = useE2EFleet(route.only ?? '', route).query.data?.pages[0]?.facets
  const roomy = useMedia(ONE_ROW)
  const tools = route.framework ? [route.framework] : (facets?.frameworks ?? [])
  const sections = sectionsFor(tools)
  const section = sectionOf(sections, tab)
  const ids = tabIds(RESULTS, section)
  const ofTests = section === 'tests'
  const open = (next: E2ETab) =>
    go(href({ name: 'e2e', tab: next, ...focusIn(next, { ...route, open: '' }) }))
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
    >
      <PageBars>
        <SectionTabs
          label="Sections of the test results"
          base={RESULTS}
          value={roomy ? tab : section}
          sections={roomy ? sections : sections.map(({ value, label }) => ({ value, label }))}
          onChange={open}
          short
          tools={
            <>
              {roomy && ofTests ? (
                <span className="e2e-strip-search">
                  <TestSearch route={route} />
                </span>
              ) : null}
              <ResultFilters route={route} facets={facets} />
            </>
          }
        />
        {!roomy && ofTests ? (
          <div className="e2e-second">
            <Segmented<E2ETab> label="Tests: view" value={tab} options={testViews} onChange={open} />
            <TestSearch route={route} />
          </div>
        ) : null}
      </PageBars>
      <div
        className="page-body fill-host e2e-results"
        role="tabpanel"
        id={ids.panel}
        aria-labelledby={ids.tab}
      >
        <Body route={route} tab={tab} tools={tools} />
      </div>
    </Page>
  )
}

/** The results of every test stack over time for the followed repositories or the only one in the filter, and the history of one test; it never opens a repository by itself. */
export const E2EPage = ({ route }: { route: ResultsRoute | TestRoute }) =>
  'test' in route ? <TestHistory repo={route.repo} test={route.test} /> : <Results route={route} />
