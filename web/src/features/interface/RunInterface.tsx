import { Fragment } from 'react'
import { useRunQuery } from '../../api/api'
import type { TestsFocus } from '../../app/route'
import { plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { Badge, Cell, CopyButton, Segmented, Stat, StatGrid, Table, Td, Th, Tooltip } from '../../ui'
import { CsvButton } from '../e2e/csv'
import { Missing, RowName, usePaged } from '../e2e/parts'
import {
  baseName,
  controlFacets,
  controlFilterLabel,
  controlTitle,
  countText,
  doubtsOf,
  kindLabel,
  linkedFrom,
  matchesControl,
  matchesView,
  moveOf,
  noBaseText,
  placeFilterLabel,
  placeText,
  roleText,
  shareOf,
  shareText,
  markOf,
  worstViews,
} from './derive'
import { controlsForAI } from './forAI'
import { paths, useRunInterface } from './interfaceApi'
import {
  Doubts,
  FilterBar,
  isNarrowed,
  NoMatch,
  NothingLeft,
  tipOf,
  Unanswered,
  Usage,
  MarkKey,
  ViewName,
  type Facet,
  type SurfaceProps,
} from './parts'
import type { ControlRow, Count, RunInterface as Answer, Unopened, ViewRow } from './types'
import { ViewPage } from './ViewPage'

const lists = ['views', 'controls'] as const
type List = (typeof lists)[number]

const listLabel: Record<List, string> = { views: 'Views', controls: 'Controls' }

const listInfo: Record<List, string> = {
  views:
    'The views of the application that the tests opened, the one that needs a test most first. A control is in use when an action of at least one test touched it. Open a view to see its controls in their places.',
  controls:
    'Every control that a test had in front of it: new ones without a test first, then those that lost their last test, then the ones that no test uses. Open one to see it on its view.',
}

const REST = 'Filter the list, or save all of it as CSV.'

type Known = Answer & { total: Count }

const Figures = ({ data, link }: { data: Known; link: SurfaceProps['link'] }) => {
  const share = shareOf(data.total)
  const { base, change, unopened, views } = data
  const move = data.gaps.length === 0 && base?.partial === false ? moveOf(data.total, base.total) : null
  const against = base ? `against ${baseName(base)}` : ''
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="interface-share"
          title="Controls in use"
          info="Of the links, buttons, fields and other controls that the tests had in front of them, the part that at least one test used. The number with an arrow is the change since the base run."
          value={shareText(share)}
          sub={countText(data.total)}
          gauge={share ?? 0}
          {...(move
            ? { delta: { text: move.text, dir: move.way, tone: move.way === 'up' ? 'ok' : 'warn' } }
            : {})}
        />
        <Stat
          id="interface-new"
          title="New without a test"
          info="Controls that the base run does not have and that no test used here. The base is the newest earlier run of the same workflow on the branch this change goes into, or on the default branch."
          {...(change === null
            ? { off: `Not available. ${noBaseText(data.no_base)}` }
            : {
                value: String(change.untested),
                tone: change.untested > 0 ? ('warn' as const) : ('neutral' as const),
                sub: `of ${plural(change.fresh, 'new control')} ${against}`,
                ...(change.untested > 0
                  ? {
                      drill: {
                        to: link({ list: 'controls', state: ['new'] }),
                        label: 'List the new controls',
                      },
                    }
                  : {}),
              })}
        />
        <Stat
          id="interface-lost"
          title="Lost the last test"
          info="Controls that a test used in the base run and that no test uses in this one."
          {...(change === null
            ? { off: 'Not available without a base run.' }
            : {
                value: String(change.lost),
                tone: change.lost > 0 ? ('warn' as const) : ('neutral' as const),
                sub: change.lost > 0 ? 'used in the base run, not here' : 'every used control kept a test',
                ...(change.lost > 0
                  ? {
                      drill: {
                        to: link({ list: 'controls', state: ['lost'] }),
                        label: 'List the controls that lost their test',
                      },
                    }
                  : {}),
              })}
        />
        <Stat
          id="interface-views"
          title="Views opened"
          info="Views of the application that at least one test opened. A view that no test opened is known by the links that lead there."
          value={String(views.length)}
          sub={
            unopened.length > 0
              ? `${unopened.length} more linked, never opened`
              : 'every view with a link to it was opened'
          }
        />
      </StatGrid>
    </div>
  )
}

const shareOfView = (v: Count): string => `${v.used} of ${plural(v.controls, 'control')} in use`

const NewControls = ({ view: v }: { view: ViewRow }) =>
  v.fresh ? (
    <span className="e2e-signs">
      <span className="mono">{v.fresh}</span>
      {v.untested ? <Badge tone="warn">{`${v.untested} without a test`}</Badge> : null}
    </span>
  ) : (
    '–'
  )

type ViewRowsProps = {
  data: Known
  views: readonly ViewRow[]
  unopened: readonly Unopened[]
  narrowed: boolean
  link: SurfaceProps['link']
  focus: TestsFocus
}

const ViewRows = ({ data, views, unopened, narrowed, link, focus }: ViewRowsProps) => {
  const { shown, more } = usePaged(views, REST)
  const compared = data.change !== null
  const checked = data.views.some((v) => v.problems !== null)
  const blank = (
    <>
      {compared ? <td className="e2e-opt-project" /> : null}
      {checked ? <td className="e2e-opt-project" /> : null}
      <td className="e2e-opt-attempts" />
    </>
  )
  return (
    <Table className="ln-table e2e-table" label="Views that the tests opened" sticky>
      <thead>
        <tr>
          <Th>View</Th>
          <Th className="ui-w-use">In use</Th>
          {compared ? <Th className="ui-w-new e2e-opt-project">New controls</Th> : null}
          {checked ? (
            <Th num className="e2e-w-num e2e-opt-project">
              Problems
            </Th>
          ) : null}
          <Th num className="e2e-w-tight e2e-opt-attempts">
            Tests
          </Th>
        </tr>
      </thead>
      <tbody>
        {shown.map((v) => (
          <tr key={v.view}>
            <Td label="View">
              <span className="dt-cell">
                <RowName
                  to={link({ ...focus, page: v.view })}
                  tip={tipOf(v.view, `${shareOfView(v)}, opened by ${plural(v.tests, 'test')}`)}
                  sub={[
                    `${v.used} of ${v.controls}`,
                    v.untested ? `${v.untested} new without a test` : '',
                    v.problems ? plural(v.problems, 'problem') : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                >
                  <ViewName view={v.view} />
                </RowName>
                {v.state === 'new' ? (
                  <Badge tone="info" title="The tests of the base run did not open this view.">
                    New view
                  </Badge>
                ) : null}
              </span>
            </Td>
            <Td label="In use" className="ui-use">
              <Usage count={v} />
            </Td>
            {compared ? (
              <Td label="New controls" className="e2e-opt-project">
                <NewControls view={v} />
              </Td>
            ) : null}
            {checked ? (
              <Td label="Problems" className="col-num mono e2e-opt-project">
                {v.problems === null ? (
                  <Missing how="No accessibility tool checked this view." />
                ) : (
                  v.problems || '–'
                )}
              </Td>
            ) : null}
            <Td label="Tests" className="col-num mono e2e-opt-attempts">
              {v.tests}
            </Td>
          </tr>
        ))}
        {more ? (
          <tr>
            <td colSpan={2}>{more}</td>
            {blank}
          </tr>
        ) : null}
      </tbody>
      {data.shared.controls > 0 && !narrowed ? (
        <tbody>
          <tr className="dt-group">
            <td colSpan={2}>On several views, counted once</td>
            {blank}
          </tr>
          <tr>
            <Td label="View">
              <RowName
                to={link({ list: 'controls', place: ['shared'] })}
                tip="List the controls that several views share"
                sub={`${data.shared.used} of ${data.shared.controls}`}
              >
                Header, navigation, tabs and other shared parts
              </RowName>
            </Td>
            <Td label="In use" className="ui-use">
              <Usage count={data.shared} />
            </Td>
            {blank}
          </tr>
        </tbody>
      ) : null}
      {unopened.length > 0 ? (
        <tbody>
          <tr className="dt-group">
            <td colSpan={2}>Never opened by a test, though a link leads there</td>
            {blank}
          </tr>
          {unopened.map((u) => (
            <tr key={u.view}>
              <Td label="View">
                <RowName
                  to={null}
                  tip={tipOf(u.view, linkedFrom(u))}
                  trail={linkedFrom(u)}
                  sub={linkedFrom(u)}
                >
                  <ViewName view={u.view} />
                </RowName>
              </Td>
              <Td label="In use" className="ui-use">
                <span className="ln-quiet">not opened</span>
              </Td>
              {blank}
            </tr>
          ))}
        </tbody>
      ) : null}
    </Table>
  )
}

const signsOf = (c: ControlRow): string[] => [
  ...(c.state === 'new' ? ['New'] : []),
  ...(c.lost ? ['Lost its test'] : []),
]

const Control = ({ control: c, to }: { control: ControlRow; to: string | null }) => {
  const role = roleText(c.role)
  const where = c.view || plural(c.views, 'view')
  const signs = signsOf(c)
  return (
    <tr>
      <Td label="Control">
        <span className="dt-cell">
          <MarkKey mark={markOf(c)} />
          <RowName
            to={to}
            tip={tipOf(`${controlTitle(c)}, ${role}`, `${where}, in ${placeText(c)}`)}
            trail={role}
            sub={[...signs, role, where].join(' · ')}
          >
            {controlTitle(c)}
          </RowName>
        </span>
      </Td>
      <Td label="Flags" className="e2e-opt-signs">
        <span className="e2e-signs">
          {signs.map((s) => (
            <Badge key={s} tone={c.tests > 0 ? 'neutral' : 'warn'}>
              {s}
            </Badge>
          ))}
        </span>
      </Td>
      <Td label="View" className="e2e-opt-project">
        <Tooltip title={where}>
          {({ onPointerEnter, onPointerLeave }) => (
            <span className="ln-quiet" onPointerEnter={onPointerEnter} onPointerLeave={onPointerLeave}>
              {c.view ? <ViewName view={c.view} /> : where}
            </span>
          )}
        </Tooltip>
      </Td>
      <Td label="Tests" className="col-num mono">
        {c.tests || '–'}
      </Td>
    </tr>
  )
}

type ControlRowsProps = {
  rows: readonly ControlRow[]
  rest: string
  link: SurfaceProps['link']
  focus: TestsFocus
}

const ControlRows = ({ rows, rest, link, focus }: ControlRowsProps) => {
  const { shown, more } = usePaged(rows, rest)
  return (
    <>
      <Table className="ln-table e2e-table" label="Controls that the tests had in front of them" sticky>
        <thead>
          <tr>
            <Th>Control</Th>
            <Th className="ui-w-signs e2e-opt-signs">Flags</Th>
            <Th className="ui-w-view e2e-opt-project">View</Th>
            <Th num className="e2e-w-tight">
              Tests
            </Th>
          </tr>
        </thead>
        <tbody>
          {shown.map((c) => {
            const page = c.view || c.on
            return (
              <Control key={c.id} control={c} to={page ? link({ ...focus, page, control: c.id }) : null} />
            )
          })}
        </tbody>
      </Table>
      {more}
    </>
  )
}

const facetsOf = (controls: readonly ControlRow[]): Facet[] => {
  const { state, kind, place } = controlFacets(controls)
  return [
    { key: 'state', label: 'State', options: state, labels: controlFilterLabel },
    { key: 'kind', label: 'Kind', options: kind, labels: kindLabel },
    { key: 'place', label: 'Place', options: place, labels: placeFilterLabel },
  ]
}

const counted = (n: number, of: number, what: string): string =>
  n === of ? plural(of, what) : `${n} of ${of}`

const Lists = ({ data, run, focus, onFocus, link }: SurfaceProps & { data: Known }) => {
  const room = useRoomForLists(48)
  const facts = useRunQuery(run).currentData?.run ?? run
  const list = lists.find((l) => l === focus.list) ?? 'views'
  const views = worstViews(data.views).filter((v) => matchesView(v.view, focus.q))
  const unopened = data.unopened.filter((u) => matchesView(u.view, focus.q))
  const controls = data.controls.filter((c) => matchesControl(c, focus))
  const { total } = data
  const cut = data.controls.length < total.controls
  const rest = cut
    ? `The first ${data.controls.length} of ${plural(total.controls, 'control')} are in this page. The CSV file has all of them.`
    : REST
  const body = {
    views: () =>
      views.length + unopened.length > 0 ? (
        <ViewRows
          data={data}
          views={views}
          unopened={unopened}
          narrowed={Boolean(focus.q)}
          link={link}
          focus={focus}
        />
      ) : (
        <NoMatch what="view" focus={focus} onFocus={onFocus} />
      ),
    controls: () =>
      controls.length > 0 ? (
        <ControlRows rows={controls} rest={rest} link={link} focus={focus} />
      ) : (
        <NoMatch what="control" focus={focus} onFocus={onFocus} />
      ),
  }[list]
  return (
    <>
      <FilterBar
        facets={list === 'views' ? [] : facetsOf(data.controls)}
        search={list === 'views' ? 'Search views' : 'Search controls'}
        focus={focus}
        onFocus={onFocus}
      />
      <Cell
        id="interface-view"
        size={room ? 'fill' : 'grow'}
        body="list"
        scroll={room}
        title={list === 'views' ? 'Views of the application' : 'Controls of the application'}
        meta={
          list === 'views'
            ? counted(views.length, data.views.length, 'view')
            : isNarrowed(focus)
              ? counted(controls.length, data.controls.length, 'control')
              : plural(total.controls, 'control')
        }
        info={listInfo[list]}
        actions={
          <>
            <Segmented<List>
              label="Lists about the interface"
              value={list}
              options={lists.map((l) => ({ value: l, label: listLabel[l] }))}
              onChange={(l) => {
                document.querySelector('#interface-view > .cell-body')?.scrollTo({ top: 0 })
                onFocus({ list: l, ...(focus.q ? { q: focus.q } : {}) })
              }}
            />
            <CopyButton
              className="e2e-copy"
              text={() => controlsForAI(data, facts, location.href)}
              subject="controls for AI"
              label="Copy controls for AI"
              disabled={total.used === total.controls}
            />
            <CsvButton
              path={paths.controls}
              params={{ repo: run.repo, id: run.id, attempt: run.attempt }}
              name="the controls of this run"
            />
          </>
        }
      >
        <Fragment key={list}>{body()}</Fragment>
      </Cell>
    </>
  )
}

/** Which controls of the interface the tests of a run used: by view, as a list, and with a view open on its map. */
export const RunInterface = (props: SurfaceProps) => {
  const { run, focus } = props
  const asked = useRunInterface(run)
  const data = asked.currentData
  if (focus.page) return <ViewPage {...props} page={focus.page} views={data?.views ?? []} />
  if (!data) return <Unanswered asked={asked} title="Interface" />
  const doubts = <Doubts said={doubtsOf(data, data.shards)} />
  const { total } = data
  if (total === null)
    return (
      <>
        {doubts}
        <NothingLeft
          title="Interface"
          headline="This run left no file about the interface"
          why="A small script from the guide notes which controls a test has in front of it and which it uses. Upload its folder as an artifact, and the share in use, a map of each view and what a change left without a test are here."
        />
      </>
    )
  const known: Known = { ...data, total }
  return (
    <>
      <Figures data={known} link={props.link} />
      {doubts}
      <Lists {...props} data={known} />
    </>
  )
}
