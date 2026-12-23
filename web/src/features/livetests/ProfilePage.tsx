import { go } from '../../app/navigate'
import { href, speedLists, speedRuns, type SpeedList, type SpeedRoute, type SpeedRuns } from '../../app/route'
import { count as countText, plural } from '../../lib/format'
import { Empty, ErrorState, Page, PageBars, SectionTabs, Skeleton, tabIds } from '../../ui'
import '../bounded.css'
import { Beside, FirstAnswer, useBeside } from '../e2e/Beside'
import { ChipPicker } from '../e2e/ChipPicker'
import { useFirstReadScope } from '../fleet/firstRead'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { useNoneFollowed } from '../overview/api'
import { useTestProfile } from './api'
import { speedKey } from './derive'
import { NoTimes } from './SendTests'
import { PackageRows, SpeedRows, type TestsBySpeed } from './SpeedRows'
import { aboutSpeed } from './speedLists'
import { SpeedTest } from './SpeedTest'
import type { ProfileRow, TestProfile } from './types'

const BASE = 'speed'

type ListProps = { data: TestProfile; route: SpeedRoute; runs: SpeedRuns }

const Tests = ({ data, route, runs, list }: ListProps & { list: TestsBySpeed }) => {
  const beside = useBeside()
  const rows = data[list]
  const { label, about, none } = aboutSpeed[list]
  const fleet = !route.only
  const named = rows.find((r) => speedKey(r) === route.open)
  const row = named ?? rows[0]
  const opened = (r: ProfileRow | null): string => {
    const { open: _was, ...rest } = route
    return href(r ? { ...rest, open: speedKey(r) } : rest)
  }
  const close = () => go(opened(null))
  return (
    <Beside
      id="speed-list"
      label={label}
      view={list}
      beside={beside}
      asked={named !== undefined}
      openId={row && speedKey(row)}
      openLabel={row?.name ?? label}
      name={row?.name ?? label}
      onClose={close}
      list={
        rows.length === 0 ? (
          <Empty title={none} />
        ) : (
          <SpeedRows
            rows={rows}
            list={list}
            label={label}
            fleet={fleet}
            to={opened}
            open={beside && row ? speedKey(row) : route.open}
            note={{ count: countText(rows.length), about }}
          />
        )
      }
      opened={
        row ? (
          <SpeedTest
            key={speedKey(row)}
            row={row}
            runs={Number(runs)}
            fleet={fleet}
            onClose={beside ? undefined : close}
          />
        ) : null
      }
    />
  )
}

const Packages = ({ data, route }: Omit<ListProps, 'runs'>) => (
  <div className="panel-frame">
    <section
      id="speed-packages"
      className="cell"
      data-panel-size="fill"
      aria-label={aboutSpeed.packages.label}
    >
      <div className="cell-body e2e-list">
        {data.packages.length === 0 ? (
          <Empty title={aboutSpeed.packages.none} />
        ) : (
          <PackageRows
            packages={data.packages}
            label={aboutSpeed.packages.label}
            fleet={!route.only}
            note={{ count: countText(data.packages.length), about: aboutSpeed.packages.about }}
          />
        )}
      </div>
    </section>
  </div>
)

type BodyProps = {
  route: SpeedRoute
  tab: SpeedList
  runs: SpeedRuns
  profile: ReturnType<typeof useTestProfile>
}

const Body = ({ route, tab, runs, profile }: BodyProps) => {
  const { data, isError, error, refetch } = profile
  const reading = useFirstReadScope() !== null
  if (data && data.tests > 0)
    return tab === 'packages' ? (
      <Packages data={data} route={route} />
    ) : (
      <Tests data={data} route={route} runs={runs} list={tab} />
    )
  if (!data && !isError && tab !== 'packages') return <FirstAnswer label={aboutSpeed[tab].label} />
  return (
    <div className="panel-frame">
      <section className="cell" data-panel-size="fill" aria-label="Test speed">
        <div className="cell-body">
          {data && reading ? (
            <GuidedEmpty title="No test times yet" why="" />
          ) : data ? (
            <NoTimes repo={route.only ?? ''} />
          ) : isError ? (
            <ErrorState error={error} repo={route.only} onRetry={() => void refetch()} />
          ) : (
            <Skeleton lines={10} />
          )}
        </div>
      </section>
    </div>
  )
}

/** Which tests are slow, which got slower and what each one took over the newest runs, for the followed repositories or one of them. */
export const ProfilePage = ({ route }: { route: SpeedRoute }) => {
  const { only = '', tab = speedLists[0], runs = speedRuns[0] } = route
  const none = useNoneFollowed()
  const profile = useTestProfile(only, Number(runs))
  const ids = tabIds(BASE, tab)
  const sectionOf = (value: SpeedList) => {
    const { label } = aboutSpeed[value]
    const count = value === 'regressions' || value === 'failing' ? profile.data?.[value].length : 0
    return count ? { value, label, count } : { value, label }
  }
  if (none)
    return (
      <Page title="Test speed" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="Test speed"
      subtitle="Which tests take longest, vary most, got slower or fail, from the times that the runs sent."
      width="wide"
    >
      <PageBars>
        <SectionTabs<SpeedList>
          label="Lists of the speed of the tests"
          base={BASE}
          value={tab}
          sections={speedLists.map(sectionOf)}
          onChange={(t) => go(href({ name: 'profile', runs, tab: t }))}
          short
          tools={
            <ChipPicker
              label="Runs"
              value={runs}
              options={[...speedRuns]
                .toSorted((a, b) => Number(a) - Number(b))
                .map((n) => ({ value: n, text: n, hint: `the newest ${plural(Number(n), 'run')}` }))}
              onSelect={(n) => {
                const chosen = speedRuns.find((r) => r === n)
                if (chosen) go(href({ ...route, runs: chosen }))
              }}
            />
          }
        />
      </PageBars>
      <div className="page-body fill-host" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        <Body route={route} tab={tab} runs={runs} profile={profile} />
      </div>
    </Page>
  )
}
