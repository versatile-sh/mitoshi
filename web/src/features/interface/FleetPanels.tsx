import { useContext, useMemo, type ReactElement, type ReactNode } from 'react'
import { href, type InterfaceRoute } from '../../app/route'
import { TimeSeries } from '../../lib/chart'
import { DAY } from '../../lib/chart/chartKit'
import { count } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { usePrefs } from '../../lib/prefs'
import { Cell, Empty, OrgScope, Segmented } from '../../ui'
import '../bounded.css'
import { GuidedEmpty } from '../onboarding/empty'
import { byShare, linesOf, measured, MOST_LINES, ruleKey, viewKey, type Measure } from './fleet'
import { aboutList, coverageOf, PHONE, sizeOf, type InterfaceList } from './fleetText'
import { RuleRows, ViewRows, WorkflowRows } from './FleetRows'
import './interface.css'
import { setUpInterface } from './parts'
import type { FleetInterface } from './types'

const MANY = 30

/** The answer about every followed repository, or about the one in the address. */
export type FleetProps = { data: FleetInterface; route: InterfaceRoute }

type ListPanelProps = FleetProps & { id: string; title: string; rows?: number; actions?: ReactNode }

/** Why a list has no row: nothing was measured, or nothing was found. */
export const NoRow = ({ list, data }: { list: InterfaceList; data: FleetInterface }) => {
  if (list === 'accessibility' && data.repos.some((r) => r.latest && r.latest.problems !== null))
    return (
      <Empty title="No problem found">
        The tools found nothing in these runs. They see only a part of what can be wrong.
      </Empty>
    )
  return list === 'accessibility' ? (
    <GuidedEmpty
      title="No accessibility result in these runs"
      why="Check your pages with axe or pa11y in the tests you have and keep the JSON that these tools write."
      action={setUpInterface}
    />
  ) : (
    <GuidedEmpty
      title="No interface file in these runs"
      why="The script of the guide notes which controls a test has in front of it and which it uses."
      action={setUpInterface}
    />
  )
}

/** The address of a section with nothing open in it. */
export const sectionOf = ({ only }: InterfaceRoute, tab: InterfaceList): InterfaceRoute => ({
  name: 'interface',
  ...(only ? { only } : {}),
  tab,
})

const allOf = (route: InterfaceRoute, list: InterfaceList, data: FleetInterface) => {
  const size = sizeOf[list](data)
  return size > 0 ? { seeAll: { to: href(sectionOf(route, list)), label: `All ${count(size)}` } } : {}
}

/** The views with the smallest share of used controls, each opening in its list. */
export const ViewsPanel = ({ id, title, data, route, rows = MANY, actions }: ListPanelProps) => (
  <Cell
    id={id}
    size="fill"
    body="list"
    scroll
    title={title}
    info={aboutList.views.about}
    actions={actions}
    {...allOf(route, 'views', data)}
  >
    {data.views.length === 0 ? (
      <NoRow list="views" data={data} />
    ) : (
      <ViewRows
        rows={data.views.slice(0, rows)}
        label={aboutList.views.label}
        fleet={!route.only}
        to={(v) => href({ ...sectionOf(route, 'views'), open: viewKey(v) })}
      />
    )}
  </Cell>
)

/** The workflows with the smallest share of controls in use, each opening its newest run. */
export const WorkflowsPanel = ({ id, title, data, route, rows = MANY, actions }: ListPanelProps) => {
  const repos = useMemo(() => byShare(data.repos), [data])
  return (
    <Cell
      id={id}
      size="fill"
      body="list"
      scroll
      title={title}
      info={aboutList.workflows.about}
      actions={actions}
      {...allOf(route, 'workflows', data)}
    >
      <WorkflowRows rows={repos.slice(0, rows)} label={aboutList.workflows.label} fleet={!route.only} />
    </Cell>
  )
}

/** The accessibility rules that found something in the most runs, each opening in its list. */
export const RulesPanel = ({ id, title, data, route, rows = MANY, actions }: ListPanelProps) => (
  <Cell
    id={id}
    size="fill"
    body="list"
    scroll
    title={title}
    info={aboutList.accessibility.about}
    actions={actions}
    {...allOf(route, 'accessibility', data)}
  >
    {data.rules.length === 0 ? (
      <NoRow list="accessibility" data={data} />
    ) : (
      <RuleRows
        rows={data.rules.slice(0, rows)}
        label={aboutList.accessibility.label}
        fleet={!route.only}
        to={(r) => href({ ...sectionOf(route, 'accessibility'), open: ruleKey(r) })}
      />
    )}
  </Cell>
)

/** The lists of the page that stand alone on a board too, by the name of their panel there. */
export const boardLists: Record<string, (props: ListPanelProps) => ReactElement> = {
  'interface-newest': WorkflowsPanel,
  'interface-views': ViewsPanel,
  'interface-rules': RulesPanel,
}

const drawn: Record<Measure, { option: string; title: string; info: string }> = {
  use: {
    option: 'In use',
    title: 'Controls in use',
    info: 'The part of the controls in front of the tests that at least one test used, in the last run of each day on the default branch. One line for each workflow.',
  },
  problems: {
    option: 'Problems',
    title: 'Accessibility problems',
    info: 'The accessibility problems on the views that the tests checked, in the last run of each day on the default branch. One line for each workflow.',
  },
}

type TrendPanelProps = FleetProps & {
  title?: string
  size: 'fill' | 'm'
  picked: Measure
  onPick: (next: Measure) => void
}

/** How the controls in use or the accessibility problems went over the days, a line for each workflow. */
export const TrendPanel = ({ title, data, route, size, picked, onPick }: TrendPanelProps) => {
  const { timezone } = usePrefs()
  const fleet = !route.only
  const org = useContext(OrgScope)
  const phone = useMedia(PHONE)
  const from = coverageOf(data)
  const { has, measure, lines } = useMemo(() => {
    const some = measured(data.trend)
    const shown = some.find((m) => m === picked) ?? some[0] ?? 'use'
    return { has: some, measure: shown, lines: linesOf(data, shown, fleet, timezone, org) }
  }, [data, picked, fleet, timezone, org])
  const look = drawn[measure]
  return (
    <Cell
      id="interface-trend"
      size={size}
      body="chart"
      title={title ?? look.title}
      info={phone ? `${look.info} Read from ${from.text}. ${from.tip}` : look.info}
      meta={
        data.repos.length > MOST_LINES
          ? `the ${MOST_LINES} workflows with the most controls`
          : phone
            ? from.short
            : undefined
      }
      actions={
        has.length > 1 ? (
          <Segmented<Measure>
            label="What to draw over time"
            value={measure}
            options={has.map((m) => ({ value: m, label: drawn[m].option }))}
            onChange={onPick}
          />
        ) : undefined
      }
    >
      {lines ? (
        <TimeSeries
          label={`${look.title} by day`}
          axis={lines.axis}
          size={DAY}
          series={lines.series}
          form="line"
          kind={measure === 'use' ? 'percent' : 'count'}
        />
      ) : (
        <Empty title="No run to draw" />
      )}
    </Cell>
  )
}
