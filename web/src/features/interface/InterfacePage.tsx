import { go } from '../../app/navigate'
import { href, interfaceTabs, type InterfaceRoute, type InterfaceTab } from '../../app/route'
import { useMedia } from '../../lib/media'
import {
  AtTabsEnd,
  Cell,
  ErrorState,
  Icon,
  Menu,
  Page,
  PageBars,
  Popover,
  SectionTabs,
  Skeleton,
  tabIds,
  Tip,
} from '../../ui'
import '../bounded.css'
import { FirstAnswer } from '../e2e/Beside'
import { SaveItem } from '../e2e/ListBar'
import { GuidedEmpty, NoFollowedRepos, useWidenAction } from '../onboarding/empty'
import { KEEP_HISTORY_COMMAND } from '../onboarding/snippets'
import { useNoneFollowed } from '../overview/api'
import { useWindowArg } from '../performance/useWindow'
import { aboutList, coverageOf, PHONE, sizeOf } from './fleetText'
import { FleetList, widthsOf } from './FleetLists'
import { FleetOverview, OverviewWaiting } from './FleetOverview'
import './interface.css'
import { paths, useFleetInterfaceQuery } from './interfaceApi'
import { setUpInterface } from './parts'
import type { FleetInterface } from './types'

const BASE = 'interface-tests'

const tabLabel: Record<InterfaceTab, string> = {
  overview: 'Overview',
  workflows: 'Workflows',
  views: 'Views',
  accessibility: 'Accessibility',
}

/** Why there is nothing to say about the interface yet, and what to do. */
export const Nothing = ({ id, kept }: { id?: string; kept: boolean }) => {
  const widen = useWidenAction()
  return (
    <Cell title="Interface" size="fill" body="list" {...(id ? { id } : {})}>
      {kept ? (
        <GuidedEmpty
          title="No run in this time range says anything about the interface"
          why="Let your browser tests note which controls they use, or keep the result of axe or pa11y, and upload the files as an artifact. Each new run is added here."
          action={widen ?? setUpInterface}
        />
      ) : (
        <GuidedEmpty
          title="This server keeps no test history"
          why="The interface over time is read from the store. Start Mitoshi with one, and each new run is added."
          action={{ kind: 'command', code: KEEP_HISTORY_COMMAND, label: 'keep history command' }}
        />
      )}
    </Cell>
  )
}

const savedLists = { views: 'views', accessibility: 'rules' } as const

type SaveMenuProps = { list: keyof typeof savedLists; repo: string }

const SaveMenu = ({ list, repo }: SaveMenuProps) => {
  const scope = useWindowArg(repo)
  const label = 'More about this list'
  return (
    <AtTabsEnd base={BASE}>
      <Popover
        label={label}
        placement="end"
        caret={false}
        triggerClassName="is-quiet"
        trigger={<Icon name="more" size={16} />}
      >
        {(close) => (
          <Menu label={label}>
            <SaveItem path={paths.fleet} params={{ ...scope, list: savedLists[list] }} onDone={close}>
              {`Save the ${savedLists[list]} as CSV`}
            </SaveItem>
          </Menu>
        )}
      </Popover>
    </AtTabsEnd>
  )
}

const ReadFrom = ({ data }: { data: FleetInterface }) => {
  const { text, tip } = coverageOf(data)
  return (
    <Tip tip={tip} placement="below" align="end">
      <span className="tab-count">{text}</span>
    </Tip>
  )
}

const Waiting = ({ tab }: { tab: InterfaceTab }) => {
  if (tab === 'overview') return <OverviewWaiting />
  if (tab !== 'workflows') return <FirstAnswer label={aboutList[tab].label} className={widthsOf[tab]} />
  return (
    <div className="panel-frame">
      <section className="cell" data-panel-size="fill" aria-label={aboutList[tab].label}>
        <div className="cell-body">
          <Skeleton lines={12} />
        </div>
      </section>
    </div>
  )
}

type BodyProps = { route: InterfaceRoute; query: ReturnType<typeof useFleetInterfaceQuery> }

const Body = ({ route, query }: BodyProps) => {
  const data = query.currentData ?? query.data
  const { only = '', tab = interfaceTabs[0] } = route
  if (!data && !query.isError) return <Waiting tab={tab} />
  if (!data)
    return (
      <div className="panel-frame">
        <section className="cell" data-panel-size="fill" aria-label="Interface">
          <div className="cell-body">
            <ErrorState error={query.error} repo={only} onRetry={() => void query.refetch()} />
          </div>
        </section>
      </div>
    )
  if (data.repos.length === 0) return <Nothing kept={data.stored_history} />
  if (tab === 'overview') return <FleetOverview data={data} route={route} />
  return (
    <>
      {tab !== 'workflows' && sizeOf[tab](data) > 0 ? <SaveMenu list={tab} repo={only} /> : null}
      <FleetList list={tab} data={data} route={route} />
    </>
  )
}

/** How well the tests cover the interface of the followed repositories, or of the only one in the filter: the controls they use, the views they leave alone and the accessibility problems that come back. It opens no repository by itself. */
export const InterfacePage = ({ route }: { route: InterfaceRoute }) => {
  const { only = '', tab = interfaceTabs[0] } = route
  const none = useNoneFollowed()
  const phone = useMedia(PHONE)
  const query = useFleetInterfaceQuery(useWindowArg(only))
  const data = query.currentData ?? query.data
  const ids = tabIds(BASE, tab)
  const sectionOf = (value: InterfaceTab) => {
    const count = data && value !== 'overview' ? sizeOf[value](data) : 0
    return count > 0 ? { value, label: tabLabel[value], count } : { value, label: tabLabel[value] }
  }
  if (none)
    return (
      <Page title="Interface" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="Interface"
      subtitle="Which controls of the interface the tests use, and which accessibility problems the pages have, read from files that the tests leave."
      width="wide"
    >
      <PageBars>
        <SectionTabs<InterfaceTab>
          label="Sections about the interface"
          base={BASE}
          value={tab}
          sections={interfaceTabs.map(sectionOf)}
          onChange={(t) => go(href({ name: 'interface', tab: t }))}
          short
          tools={data && data.repos.length > 0 && !phone ? <ReadFrom data={data} /> : null}
        />
      </PageBars>
      <div className="page-body fill-host" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        <Body route={route} query={query} />
      </div>
    </Page>
  )
}
