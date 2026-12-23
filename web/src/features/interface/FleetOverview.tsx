import { useMemo } from 'react'
import { replacePlace } from '../../app/address'
import { href } from '../../app/route'
import { count, plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { Cell, Segmented, Skeleton, Stat, StatGrid } from '../../ui'
import '../e2e/results.css'
import { ROOM_ROWS } from '../fleet/room'
import { countText, severityCounts, severityOf, shareOf, shareText, sumOf } from './derive'
import { totalsOf } from './fleet'
import { RulesPanel, sectionOf, TrendPanel, ViewsPanel, WorkflowsPanel, type FleetProps } from './FleetPanels'

const FEW = 6

const figures = {
  use: {
    title: 'Controls in use',
    info: 'Of the links, buttons, fields and other controls that the tests had in front of them, the part that at least one test used, in the newest run of each workflow. The number with an arrow is the change since the first run of the time range.',
  },
  untouched: {
    title: 'Untouched views',
    info: 'Views that a test opened without using a single control on them, in the newest run of each workflow.',
  },
  unopened: {
    title: 'Never opened',
    info: 'Views that no test opened in the newest run of each workflow. They are known by the links that lead there.',
  },
  problems: {
    title: 'Accessibility problems',
    info: 'What axe or pa11y found on the views that the tests checked, in the newest run of each workflow. One rule about one element is one problem, however many views have the element.',
  },
}

const panels = { top: 'Least covered', rules: 'Recurring problems', trend: 'Over time' }

const Figures = ({ data, route }: FleetProps) => {
  const { use, files, move, unopened, problems, checked } = useMemo(() => totalsOf(data.repos), [data])
  const { views, untouched } = data.counts
  const found = problems ? sumOf(problems) : 0
  const grave = problems?.some((s) => severityOf(s.severity).tone === 'danger') ?? false
  const noFile = { off: 'No run left an interface file.' }
  return (
    <StatGrid>
      <Stat
        id="interface-use"
        {...figures.use}
        {...(use
          ? {
              value: shareText(shareOf(use)),
              sub: `${countText(use)} in ${plural(files, 'newest run')}`,
            }
          : noFile)}
        {...(move
          ? {
              delta: {
                text: move.by,
                unit: 'points',
                dir: move.way,
                tone: move.way === 'up' ? ('ok' as const) : ('warn' as const),
              },
            }
          : {})}
        drill={{ to: href(sectionOf(route, 'workflows')), label: 'List the workflows' }}
      />
      <Stat
        id="interface-untouched"
        {...figures.untouched}
        {...(use
          ? { value: count(untouched), sub: `of ${plural(views, 'view')} that tests opened` }
          : noFile)}
        drill={{ to: href(sectionOf(route, 'views')), label: 'List the views' }}
      />
      <Stat
        id="interface-unopened"
        {...figures.unopened}
        {...(unopened === null
          ? noFile
          : {
              value: count(unopened),
              sub: `of ${plural(views + unopened, 'known view')}`,
            })}
        drill={{ to: href(sectionOf(route, 'workflows')), label: 'List the workflows' }}
      />
      <Stat
        id="interface-problems"
        {...figures.problems}
        {...(problems
          ? {
              value: count(found),
              tone: found === 0 ? ('neutral' as const) : grave ? ('danger' as const) : ('warn' as const),
              sub:
                found > 0
                  ? `${severityCounts(problems)} on ${plural(checked, 'view')}`
                  : `on ${plural(checked, 'checked view')}`,
            }
          : { off: 'No tool checked the pages.' })}
        drill={{ to: href(sectionOf(route, 'accessibility')), label: 'List the problems by rule' }}
      />
    </StatGrid>
  )
}

const frameOf = (room: boolean): string => `panel-frame e2e-overview${room ? '' : ' is-whole'}`

const waitingFor = (part: keyof typeof panels, lines: number) => (
  <Cell id={`interface-${part}`} size="fill" title={panels[part]}>
    <Skeleton lines={lines} />
  </Cell>
)

/** The places of the overview before its first answer, so that nothing moves when it comes. */
export const OverviewWaiting = () => (
  <>
    <StatGrid>
      {Object.entries(figures).map(([part, figure]) => (
        <Stat key={part} id={`interface-${part}`} {...figure} />
      ))}
    </StatGrid>
    <div className={frameOf(useRoomForLists(ROOM_ROWS))}>
      {waitingFor('top', 12)}
      <div className="ui-fleet-side">
        {waitingFor('rules', 5)}
        {waitingFor('trend', 5)}
      </div>
    </div>
  </>
)

const tops = ['views', 'workflows'] as const
type Top = (typeof tops)[number]

const topLabel: Record<Top, string> = { views: 'Views', workflows: 'Workflows' }

/** How well the tests cover the interface on one screen: how many controls they use, which views they leave alone, what the accessibility tools find, and how both went over time. */
export const FleetOverview = ({ data, route }: FleetProps) => {
  const room = useRoomForLists(ROOM_ROWS)
  const rows = room ? {} : { rows: FEW }
  const top: Top = route.top ?? 'views'
  const TopPanel = { views: ViewsPanel, workflows: WorkflowsPanel }[top]
  return (
    <>
      <Figures data={data} route={route} />
      <div className={frameOf(room)}>
        <TopPanel
          id="interface-top"
          title={panels.top}
          data={data}
          route={route}
          actions={
            <Segmented<Top>
              label="What to rank"
              value={top}
              options={tops.map((t) => ({ value: t, label: topLabel[t] }))}
              onChange={(v) => {
                const { top: _was, ...rest } = route
                replacePlace(href(v === 'workflows' ? { ...rest, top: v } : rest))
              }}
            />
          }
          {...rows}
        />
        <div className="ui-fleet-side">
          <RulesPanel id="interface-rules" title={panels.rules} data={data} route={route} {...rows} />
          <TrendPanel
            title={panels.trend}
            data={data}
            route={route}
            size={room ? 'fill' : 'm'}
            picked={route.chart ?? 'use'}
            onPick={(v) => {
              const { chart: _was, ...rest } = route
              replacePlace(href(v === 'problems' ? { ...rest, chart: v } : rest))
            }}
          />
        </div>
      </div>
    </>
  )
}
