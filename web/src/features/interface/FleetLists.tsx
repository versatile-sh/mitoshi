import { useMemo } from 'react'
import { replacePlace } from '../../app/address'
import { go } from '../../app/navigate'
import { href, runHref, type InterfaceRoute } from '../../app/route'
import { count } from '../../lib/format'
import { Beside, useBeside } from '../e2e/Beside'
import { useE2EReport } from '../e2e/e2eApi'
import { viewTitle } from './derive'
import { byShare, ruleKey, viewKey } from './fleet'
import { aboutList, sizeOf, type InterfaceList } from './fleetText'
import { NoRow, sectionOf, type FleetProps } from './FleetPanels'
import { RuleRows, ViewRows, WorkflowRows } from './FleetRows'
import { FromRun } from './FromRun'
import { OpenRule } from './OpenRule'
import { OpenView } from './OpenView'
import { INTERFACE } from './sources'
import type { FleetView } from './types'

const LIST = 'interface-fleet'

/** The widths of a list and of what it opens. */
export const widthsOf = { views: 'is-views', accessibility: 'is-rules' }

const noteOf = (list: InterfaceList, data: FleetProps['data']) => ({
  count: count(sizeOf[list](data)),
  about: aboutList[list].about,
})

type OpenedViewProps = {
  view: FleetView
  route: InterfaceRoute
  at: string
  onClose?: (() => void) | undefined
}

const OpenedView = ({ view: v, route, at, onClose }: OpenedViewProps) => {
  const run = { repo: v.repo, id: v.run_id, attempt: v.run_attempt }
  const report = useE2EReport(run).currentData
  return (
    <OpenView
      view={v.view}
      row={undefined}
      picked={route.picked ?? {}}
      onPick={(picked) => replacePlace(href({ ...sectionOf(route, 'views'), open: at, picked }))}
      onClose={onClose}
      run={run}
      report={report}
      link={(focus) => runHref(run, { tab: 'tests', tests: focus })}
      from={<FromRun of={v} says="In the newest run," tests={{ tool: INTERFACE, page: v.view }} />}
    />
  )
}

const Views = ({ data, route }: FleetProps) => {
  const beside = useBeside()
  const named = data.views.find((v) => viewKey(v) === route.open)
  const view = named ?? data.views[0]
  const at = view && viewKey(view)
  const bare = sectionOf(route, 'views')
  const close = () => go(href(bare))
  const name = view ? viewTitle(view.view) : aboutList.views.label
  return (
    <Beside
      id={LIST}
      className={widthsOf.views}
      label={aboutList.views.label}
      view="views"
      beside={beside}
      asked={named !== undefined}
      openId={at}
      openLabel={name}
      name={name}
      onClose={close}
      list={
        data.views.length === 0 ? (
          <NoRow list="views" data={data} />
        ) : (
          <ViewRows
            rows={data.views}
            total={data.counts.views}
            label={aboutList.views.label}
            fleet={!route.only}
            note={noteOf('views', data)}
            to={(v) => href({ ...bare, open: viewKey(v) })}
            open={beside ? at : route.open}
          />
        )
      }
      opened={
        view && at ? (
          <OpenedView key={at} view={view} route={route} at={at} onClose={beside ? undefined : close} />
        ) : null
      }
    />
  )
}

const Rules = ({ data, route }: FleetProps) => {
  const beside = useBeside()
  const named = data.rules.find((r) => ruleKey(r) === route.open)
  const rule = named ?? data.rules[0]
  const bare = sectionOf(route, 'accessibility')
  const close = () => go(href(bare))
  const name = rule?.title ?? aboutList.accessibility.label
  return (
    <Beside
      id={LIST}
      className={widthsOf.accessibility}
      label={aboutList.accessibility.label}
      view="accessibility"
      beside={beside}
      asked={named !== undefined}
      openId={rule && ruleKey(rule)}
      openLabel={name}
      name={name}
      onClose={close}
      list={
        data.rules.length === 0 ? (
          <NoRow list="accessibility" data={data} />
        ) : (
          <RuleRows
            rows={data.rules}
            total={data.counts.rules}
            label={aboutList.accessibility.label}
            fleet={!route.only}
            note={noteOf('accessibility', data)}
            to={(r) => href({ ...bare, open: ruleKey(r) })}
            open={beside && rule ? ruleKey(rule) : route.open}
          />
        )
      }
      opened={rule ? <OpenRule key={ruleKey(rule)} rule={rule} onClose={beside ? undefined : close} /> : null}
    />
  )
}

const nothingOpen = { beside: false, opened: null, openId: undefined, asked: false, onClose: () => {} }

const Workflows = ({ data, route }: FleetProps) => {
  const repos = useMemo(() => byShare(data.repos), [data])
  const { label } = aboutList.workflows
  return (
    <Beside
      {...nothingOpen}
      id={LIST}
      label={label}
      view="workflows"
      openLabel={label}
      name={label}
      list={<WorkflowRows rows={repos} label={label} fleet={!route.only} note={noteOf('workflows', data)} />}
    />
  )
}

const lists = { workflows: Workflows, views: Views, accessibility: Rules }

/** One list about the interface of the fleet; a view and a rule open beside it, and a workflow is its newest run. */
export const FleetList = ({ list, ...rest }: FleetProps & { list: InterfaceList }) => {
  const List = lists[list]
  return <List {...rest} />
}
