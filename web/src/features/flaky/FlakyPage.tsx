import { go } from '../../app/navigate'
import { flakyLists, href, type FlakyList, type FlakyRoute } from '../../app/route'
import { count as countText } from '../../lib/format'
import { ErrorState, Page, PageBars, SectionTabs, tabIds, Tip } from '../../ui'
import '../bounded.css'
import { Beside, FirstAnswer, useBeside } from '../e2e/Beside'
import { NoFollowedRepos } from '../onboarding/empty'
import { useNoneFollowed } from '../overview/api'
import { useFlaky } from './api'
import { coverageText, readText } from './coverage'
import { testKey } from './derive'
import './flaky.css'
import { aboutFlaky, flakyLabels, FlakyRows } from './FlakyRows'
import { History } from './History'
import { NoFlaky } from './NoFlaky'
import type { FlakyReport, FlakyTest } from './types'

const BASE = 'flaky-tests'

type ListProps = { route: FlakyRoute; list: FlakyList; report: FlakyReport; onRetry: () => void }

const List = ({ route, list, report, onRetry }: ListProps) => {
  const beside = useBeside()
  const tests = list === 'flaky' ? report.tests : report.quarantined
  const fleet = !route.only
  const named = tests.find((t) => testKey(t) === route.open)
  const test = named ?? tests[0]
  const opened = (t: FlakyTest | null): string => {
    const { open: _was, ...rest } = route
    return href(t ? { ...rest, open: testKey(t) } : rest)
  }
  const close = () => go(opened(null))
  return (
    <Beside
      id="flaky-list"
      label={`${flakyLabels[list]} tests`}
      view={list}
      beside={beside}
      asked={named !== undefined}
      openId={test && testKey(test)}
      openLabel={test?.name ?? flakyLabels[list]}
      name={test?.name ?? flakyLabels[list]}
      onClose={close}
      list={
        tests.length === 0 ? (
          <NoFlaky list={list} coverage={report.coverage} onRetry={onRetry} />
        ) : (
          <FlakyRows
            tests={tests}
            list={list}
            label={`${flakyLabels[list]} tests`}
            fleet={fleet}
            to={opened}
            open={beside && test ? testKey(test) : route.open}
            note={{ count: countText(tests.length), about: aboutFlaky[list] }}
          />
        )
      }
      opened={
        test ? (
          <History key={testKey(test)} test={test} fleet={fleet} onClose={beside ? undefined : close} />
        ) : null
      }
    />
  )
}

/** Flaky tests of the followed repositories, or of the only one in the filter, and the ones that are set aside, each with its history; it never opens a repository by itself. */
export const FlakyPage = ({ route }: { route: FlakyRoute }) => {
  const { only = '', tab = flakyLists[0] } = route
  const none = useNoneFollowed()
  const flaky = useFlaky(only)
  const ids = tabIds(BASE, tab)
  const rows = { flaky: flaky.data?.tests, quarantined: flaky.data?.quarantined }
  const sectionOf = (value: FlakyList) => {
    const count = rows[value]?.length
    return count ? { value, label: flakyLabels[value], count } : { value, label: flakyLabels[value] }
  }
  if (none)
    return (
      <Page title="Flaky tests" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="Flaky tests"
      subtitle="Tests that failed and passed on the same commit across the followed repositories, with their history and quarantine."
      width="wide"
    >
      <PageBars>
        <SectionTabs<FlakyList>
          label="Lists of flaky tests"
          base={BASE}
          value={tab}
          sections={flakyLists.map(sectionOf)}
          onChange={(t) => go(href({ name: 'flaky', tab: t }))}
          short
          tools={
            flaky.data ? (
              <Tip tip={`${coverageText(flaky.data.coverage)}.`} placement="below" align="end">
                <span className="tab-count">{readText(flaky.data.coverage)}</span>
              </Tip>
            ) : null
          }
        />
      </PageBars>
      <div className="page-body fill-host" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        {flaky.data ? (
          <List route={route} list={tab} report={flaky.data} onRetry={flaky.refetch} />
        ) : (
          <FirstAnswer
            label="Flaky tests"
            failed={
              flaky.isError ? (
                <ErrorState error={flaky.error} repo={only} onRetry={flaky.refetch} />
              ) : undefined
            }
          />
        )}
      </div>
    </Page>
  )
}
