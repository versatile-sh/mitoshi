import { useRunQuery } from '../../api/api'
import type { TestsFocus } from '../../app/route'
import { count, plural } from '../../lib/format'
import { Stat, StatGrid } from '../../ui'
import { Beside, useBeside } from '../e2e/Beside'
import { CopyItem, ListBar, SaveItem } from '../e2e/ListBar'
import {
  baseName,
  controlFacets,
  controlFilterLabel,
  countText,
  doubtsOf,
  isGoing,
  kindLabel,
  matchesControl,
  matchesView,
  moveOf,
  noBaseText,
  placeFilterLabel,
  shareOf,
  shareText,
  worstViews,
} from './derive'
import { controlsForAI } from './forAI'
import { paths, useRunInterface } from './interfaceApi'
import { ControlList, ViewList } from './InterfaceLists'
import { OpenView, type Picked } from './OpenView'
import {
  cleared,
  Doubts,
  filtersOf,
  isNarrowed,
  NoMatch,
  NothingLeft,
  Unanswered,
  type Facet,
  type SurfaceProps,
} from './parts'
import { INTERFACE } from './sources'
import type { ControlRow, Count, RunInterface as Answer } from './types'

const LIST = 'interface-view'

const lists = ['views', 'controls'] as const
type List = (typeof lists)[number]

const listLabel: Record<List, string> = { views: 'Views', controls: 'Controls' }

const listTitle: Record<List, string> = {
  views: 'Views of the application',
  controls: 'Controls of the application',
}

const listInfo: Record<List, string> = {
  views:
    'The views of the application that the tests opened, the one that needs a test most first. A control is in use when an action of at least one test touched it.',
  controls:
    'Every control that a test had in front of it: new ones without a test first, then those that lost their last test, then the ones that no test uses.',
}

type Known = Answer & { total: Count }

const Figures = ({ data, link }: { data: Known; link: SurfaceProps['link'] }) => {
  const { base, change, unopened, views } = data
  const move = data.gaps.length === 0 && base?.partial === false ? moveOf(data.total, base.total) : null
  const against = base ? `against ${baseName(base)}` : ''
  const going = isGoing(data)
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="interface-share"
          title="Controls in use"
          info={`Of the links, buttons, fields and other controls that the tests had in front of them, the part that at least one test used. ${going ? 'This run is still going, and its tests may use more of them.' : 'The number with an arrow is the change since the base run.'}`}
          value={shareText(shareOf(data.total))}
          sub={`${countText(data.total)}${going ? ' so far' : ''}`}
          {...(move
            ? {
                delta: {
                  text: move.by,
                  unit: 'points',
                  dir: move.way,
                  tone: move.way === 'up' ? 'ok' : 'warn',
                },
              }
            : {})}
        />
        <Stat
          id="interface-new"
          title="New without a test"
          info="Controls that the base run does not have and that no test used here. The base is the newest earlier run of the same workflow on the branch this change goes into, or on the default branch."
          {...(change === null
            ? { off: `Not available. ${noBaseText(data.no_base)}` }
            : {
                value: count(change.untested),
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
                value: count(change.lost),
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
          value={count(views.length)}
          sub={
            unopened.length > 0
              ? `${count(unopened.length)} more linked, never opened`
              : 'every view with a link to it was opened'
          }
        />
      </StatGrid>
    </div>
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

type At = Picked & { page: string }

const viewOf = (c: ControlRow): string => c.view || c.on

const atControl = (c: ControlRow | undefined): At | null =>
  c && viewOf(c) ? { page: viewOf(c), control: c.id } : null

const askedFor = ({ page, control, only, screen }: TestsFocus): At | null =>
  page
    ? {
        page,
        ...(control ? { control } : {}),
        ...(only ? { only } : {}),
        ...(screen ? { screen } : {}),
      }
    : null

const Lists = ({ data, run, report, focus, onFocus, link }: SurfaceProps & { data: Known }) => {
  const beside = useBeside()
  const facts = useRunQuery(run).currentData?.run ?? run
  const list = lists.find((l) => l === focus.list) ?? 'views'
  const { page: _page, control: _control, only: _only, screen: _screen, ...bare } = focus
  const views = worstViews(data.views).filter((v) => matchesView(v.view, focus.q))
  const unopened = data.unopened.filter((u) => matchesView(u.view, focus.q))
  const controls = data.controls.filter((c) => matchesControl(c, focus))
  const { total } = data
  const first = list === 'controls' ? atControl(controls[0]) : views[0] ? { page: views[0].view } : null
  const asked = askedFor(focus)
  const at: At | null = asked ?? (beside ? first : null)
  const close = () => onFocus(bare)
  const toControl = (c: ControlRow): string | null => {
    const to = atControl(c)
    return to ? link({ ...bare, ...to }) : null
  }
  const rest =
    data.controls.length < total.controls
      ? `The first ${count(data.controls.length)} of ${plural(total.controls, 'control')} are in this page. The CSV file has all of them.`
      : null
  const body = {
    views: () =>
      views.length + unopened.length > 0 ? (
        <ViewList
          views={views}
          shared={data.shared.controls > 0 && !focus.q ? data.shared : null}
          unopened={unopened}
          open={at?.page}
          to={(view) => link({ ...bare, page: view })}
          toShared={link({ list: 'controls', place: ['shared'] })}
        />
      ) : (
        <NoMatch what="view" focus={focus} onFocus={onFocus} />
      ),
    controls: () =>
      controls.length > 0 ? (
        <ControlList controls={controls} rest={rest} open={at?.control} to={toControl} />
      ) : (
        <NoMatch what="control" focus={focus} onFocus={onFocus} />
      ),
  }[list]
  return (
    <>
      <ListBar<List>
        switcher={{
          label: 'Lists about the interface',
          value: list,
          options: lists.map((l) => ({ value: l, label: listLabel[l] })),
          onChange: (l) => {
            document.querySelector(`#${LIST} > .cell-body`)?.scrollTo({ top: 0 })
            onFocus({ list: l, ...(focus.q ? { q: focus.q } : {}) })
          },
          title: listTitle[list],
          about: listInfo[list],
        }}
        search={{
          label: list === 'views' ? 'Search views' : 'Search controls',
          q: focus.q,
          onSearch: (q) => onFocus({ ...focus, q }),
        }}
        filters={list === 'views' ? [] : filtersOf(facetsOf(data.controls), focus)}
        onFilter={(key, value) => onFocus({ ...focus, [key]: value })}
        left={
          list === 'views'
            ? `${count(views.length)} of ${plural(data.views.length, 'view')}`
            : `${count(controls.length)} of ${plural(data.controls.length, 'control')}`
        }
        narrowed={isNarrowed(focus)}
        onClear={() => onFocus(cleared(focus))}
        more="More about the interface of this run"
        menu={(shut) => (
          <>
            <CopyItem
              text={() => controlsForAI(data, facts, location.href)}
              disabled={total.used === total.controls}
            >
              Copy controls for AI
            </CopyItem>
            <SaveItem
              path={paths.controls}
              params={{ repo: run.repo, id: run.id, attempt: run.attempt }}
              onDone={shut}
            >
              Save the controls as CSV
            </SaveItem>
          </>
        )}
      />
      <Beside
        id={LIST}
        className="is-views"
        label={listTitle[list]}
        view={list}
        beside={beside}
        list={body()}
        opened={
          at ? (
            <OpenView
              key={at.page}
              view={at.page}
              row={data.views.find((v) => v.view === at.page)}
              picked={at}
              onPick={(next) => onFocus({ ...bare, page: at.page, ...next })}
              onClose={beside ? undefined : close}
              run={run}
              report={report}
              link={link}
            />
          ) : null
        }
        openId={list === 'controls' ? at?.control : at?.page}
        openLabel="The open view"
        name={at ? `View ${at.page}` : 'View'}
        asked={asked !== null}
        onClose={close}
      />
    </>
  )
}

/** Which controls of the interface the tests of a run used, by view and as a list, with the open view on its map beside it. */
export const RunInterface = (props: SurfaceProps) => {
  const asked = useRunInterface(props.run)
  const data = asked.currentData
  if (!data) return <Unanswered asked={asked} title="Interface" />
  const doubts = <Doubts {...doubtsOf(data, data.shards)} />
  const { total } = data
  if (total === null)
    return (
      <>
        {doubts}
        <NothingLeft
          source={INTERFACE}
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
