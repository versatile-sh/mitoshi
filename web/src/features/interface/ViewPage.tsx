import { useEffect, useMemo, useRef, useState, type RefObject } from 'react'
import { plural } from '../../lib/format'
import { scrollBehavior } from '../../lib/motion'
import { isNotFound } from '../../lib/problem'
import { useRoomForLists } from '../../lib/media'
import {
  Badge,
  Button,
  Cell,
  Empty,
  Icon,
  LinkButton,
  Picker,
  Popover,
  RouteLink,
  Segmented,
  Skeleton,
} from '../../ui'
import { usePaged } from '../e2e/parts'
import {
  byNeed,
  controlTitle,
  layerText,
  placeText,
  roleText,
  ruleTexts,
  shareOf,
  shareText,
  markOf,
} from './derive'
import { useRunAccess, useViewMap } from './interfaceApi'
import { MOST_BOXES, OTHER, sceneOf, sizeText } from './mapMath'
import { Fold, MarkKey, SeverityMark, StateMark, Unanswered, ViewName, type SurfaceProps } from './parts'
import { ACCESSIBILITY } from './sources'
import type { AccessProblem, MapControl, SurfaceTest, ViewMap as Answer, ViewRow } from './types'
import { MapKey, ViewMap } from './ViewMap'

const picks = ['all', 'unused', 'new', 'problems'] as const
type Pick = (typeof picks)[number]

const pickLabel: Record<Pick, string> = {
  all: 'All',
  unused: 'Not used',
  new: 'New',
  problems: 'Problems',
}

const passes: Record<Pick, (c: MapControl) => boolean> = {
  all: () => true,
  unused: (c) => c.tests === 0,
  new: (c) => c.state === 'new',
  problems: (c) => c.problems.length > 0,
}

const FEW_TESTS = 20
const ROOM_REM = 44

type TestLink = (t: SurfaceTest) => string | null

const testTitle = (t: SurfaceTest): string => t.title_path.join(' › ') || 'Untitled test'

const TestList = ({ tests, to }: { tests: readonly SurfaceTest[]; to: TestLink }) => {
  const { shown, more } = usePaged(tests)
  return (
    <>
      <ul className="ui-tests">
        {shown.map((t) => {
          const at = to(t)
          return (
            <li key={`${t.tool} ${t.id}`}>
              {at ? (
                <RouteLink className="row-link" to={at}>
                  {testTitle(t)}
                </RouteLink>
              ) : (
                <span>{testTitle(t)}</span>
              )}
              <span className="ln-quiet">{[t.spec, t.project].filter(Boolean).join(' · ')}</span>
            </li>
          )
        })}
      </ul>
      {more}
    </>
  )
}

type ProblemListProps = {
  title: string
  problems: readonly AccessProblem[]
  to: (id: string) => string
  name: (p: AccessProblem) => string
}

const ProblemList = ({ title, problems, to, name }: ProblemListProps) =>
  problems.length > 0 ? (
    <div className="ui-block">
      <h3 className="ui-block-title">{title}</h3>
      <ul className="ui-tests">
        {problems.map((p) => (
          <li key={p.id} className="is-line">
            <SeverityMark severity={p.severity} />
            <RouteLink className="row-link" to={to(p.id)}>
              {name(p)}
            </RouteLink>
            <StateMark state={p.state} />
          </li>
        ))}
      </ul>
    </div>
  ) : null

type DetailProps = {
  control: MapControl
  map: Answer
  to: TestLink
  toProblem: (id: string) => string
  title: ProblemListProps['name']
}

const Detail = ({ control: c, map, to, toProblem, title }: DetailProps) => {
  const testsAt = (at: readonly number[]) => at.flatMap((i) => map.tests[i] ?? [])
  const used = testsAt(c.used_by)
  const saw = testsAt(map.opened)
  const problemsAt = (at: readonly number[]) => at.flatMap((i) => map.problems[i] ?? [])
  const facts: [string, string][] = [
    ['Kind', roleText(c.role)],
    ['Place', placeText(c)],
    ['Leads to', c.to],
    ['Test id', c.test_id],
    ['Selector', c.selector],
    ['Times on the view', c.count > 1 ? `up to ${c.count}` : ''],
    ['State', c.off ? 'never enabled in front of a test' : ''],
  ]
  return (
    <>
      <div className="ui-block">
        <h3 className="ui-block-title">
          {used.length > 0 ? `Used by ${plural(used.length, 'test')}` : 'No test used it'}
        </h3>
        {c.lost ? <p className="muted">A test used it in the base run.</p> : null}
        {used.length > 0 ? (
          <TestList tests={used} to={to} />
        ) : saw.length > 0 ? (
          <>
            <p className="muted">These tests open the view and could use it:</p>
            <TestList tests={saw.slice(0, FEW_TESTS)} to={to} />
          </>
        ) : null}
      </div>
      <ProblemList
        title={plural(c.problems.length, 'accessibility problem')}
        problems={problemsAt(c.problems)}
        to={toProblem}
        name={title}
      />
      <ProblemList
        title="For a person to judge"
        problems={problemsAt(c.doubts)}
        to={toProblem}
        name={title}
      />
      <dl className="ui-facts">
        {facts
          .filter(([, value]) => value)
          .map(([key, value]) => (
            <div key={key}>
              <dt>{key}</dt>
              <dd className={key === 'Selector' || key === 'Test id' || key === 'Leads to' ? 'mono' : ''}>
                {value}
              </dd>
            </div>
          ))}
      </dl>
    </>
  )
}

const RowHead = ({ control: c }: { control: MapControl }) => (
  <>
    <MarkKey mark={markOf(c)} />
    <span className="ui-fold-name">
      <span className="clip">{controlTitle(c)}</span>
      <span className="clip ln-quiet">{roleText(c.role)}</span>
    </span>
    {c.state === 'new' ? <Badge tone={c.tests > 0 ? 'neutral' : 'warn'}>New</Badge> : null}
    {c.lost ? <Badge tone="warn">Lost its test</Badge> : null}
    {c.problems.length > 0 ? (
      <span className="ui-flag">
        <Icon name="alert" size={14} label={plural(c.problems.length, 'accessibility problem')} />
      </span>
    ) : null}
    <span className="ui-fold-end ln-quiet">{c.tests > 0 ? plural(c.tests, 'test') : ''}</span>
  </>
)

const rowId = (id: string): string => `control-${id}`

type FrameProps = Omit<SurfaceProps, 'report'> & { map: Answer; toTest: TestLink }

const layerName = (layer: string): string => {
  if (layer === OTHER) return 'Other states of the page'
  return layer ? layerText(layer) : 'The page'
}

const useFollow = (map: RefObject<HTMLDivElement | null>, chosen: string | undefined, room: boolean) => {
  const from = useRef<'map' | 'list' | null>(null)
  useEffect(
    function followChoice() {
      const by = from.current
      from.current = null
      if (!chosen) return
      const behavior = scrollBehavior()
      if (by === 'map' || (by === null && room))
        document.getElementById(rowId(chosen))?.scrollIntoView({ block: 'nearest', behavior })
      if (by !== 'map' && room)
        map.current
          ?.querySelector(`[data-control="${CSS.escape(chosen)}"]`)
          ?.scrollIntoView({ block: 'center', behavior })
    },
    [chosen, map, room],
  )
  return (by: 'map' | 'list') => {
    from.current = by
  }
}

const Frame = ({ run, map, focus, onFocus, link, toTest }: FrameProps) => {
  const room = useRoomForLists(ROOM_REM)
  const wrap = useRef<HTMLDivElement>(null)
  const [layer, setLayer] = useState<string | null>(null)
  const { control, only, screen, ...bare } = focus
  const rows = useMemo(() => byNeed(map.controls), [map])
  const scene = useMemo(() => sceneOf(map, { screen, layer, control }), [map, screen, layer, control])
  const chosen = map.controls.find((c) => c.id === control)
  const follow = useFollow(wrap, chosen?.id, room)
  const rules = useRunAccess(run, map.problems.length === 0).currentData?.rules
  const textsOf = useMemo(() => ruleTexts(rules ?? []), [rules])
  const options = picks.filter((p) => p === 'all' || map.controls.some(passes[p]))
  const pick = options.find((p) => p === only) ?? 'all'
  const kept = rows.filter(passes[pick])
  const { shown, more } = usePaged(kept, 'Choose a box of the map to see its control here.')
  const listed = chosen && !shown.includes(chosen) ? [chosen, ...shown] : shown
  const still = { ...bare, ...(only ? { only } : {}), ...(screen ? { screen } : {}) }
  const choose = (id: string, by: 'map' | 'list') => {
    follow(by)
    setLayer(id === control ? (scene?.layer ?? null) : null)
    onFocus(id === control ? still : { ...still, control: id })
  }
  return (
    <div className={`panel-frame ui-map-frame${room ? '' : ' is-whole'}`}>
      <Cell
        id="interface-map"
        size={room ? 'fill' : 'grow'}
        scroll={room}
        title="Map"
        info="The controls in their places, as wide and as tall as the browser drew them, at the moment when a test had the most of them in front of it. What stood there at other times, in a dialog or in a menu is a layer of its own. Filled means that a test used it, dashed that none did. The arrow keys go from one to the next and Enter chooses it."
        actions={
          scene ? (
            <>
              {scene.layers.length > 1 ? (
                <Picker
                  label="Layer of the page"
                  triggerName={`Layer of the page: ${layerName(scene.layer)}`}
                  triggerClassName="chip-btn"
                  trigger={<span className="chip-value clip">{layerName(scene.layer)}</span>}
                  options={scene.layers.map((l) => ({ value: l, text: layerName(l) }))}
                  value={scene.layer}
                  onSelect={(l) => {
                    setLayer(l)
                    if (chosen && scene.home !== l) onFocus(still)
                  }}
                />
              ) : null}
              {map.screens.length > 1 ? (
                <Picker
                  label="Size of the window"
                  triggerName={`Size of the window: ${sizeText(scene.screen.viewport)}`}
                  triggerClassName="chip-btn"
                  trigger={<span className="chip-value mono">{sizeText(scene.screen.viewport)}</span>}
                  options={map.screens.map((s) => ({ value: String(s.screen), text: sizeText(s.viewport) }))}
                  value={String(scene.screen.screen)}
                  onSelect={(s) => {
                    const stays = chosen?.places.some((p) => String(p.screen) === s)
                    onFocus({ ...still, screen: s, ...(chosen && stays ? { control: chosen.id } : {}) })
                  }}
                />
              ) : (
                <span className="muted mono">{sizeText(scene.screen.viewport)}</span>
              )}
            </>
          ) : undefined
        }
      >
        <div className="ui-map-body" ref={wrap}>
          <MapKey problems={map.problems.some((p) => !p.review)} />
          {scene && scene.drawn.length > 0 ? (
            <ViewMap
              key={`${map.view} ${scene.screen.screen} ${scene.layer}`}
              label={`Controls of ${map.view}`}
              scene={scene}
              chosen={chosen?.id}
              kept={pick === 'all' ? null : new Set(kept.map((c) => c.id))}
              onChoose={(id) => choose(id, 'map')}
            />
          ) : (
            <Empty title="Nothing to draw">No control of this view had a place on the page.</Empty>
          )}
          {scene && scene.left > 0 ? (
            <p className="e2e-more muted">
              The map draws the first {MOST_BOXES} controls. The list has every one.
            </p>
          ) : null}
        </div>
      </Cell>
      <Cell
        id="interface-list"
        size={room ? 'fill' : 'grow'}
        body="list"
        scroll={room}
        title="Controls"
        info="The controls of this view: new ones without a test first, then those that lost their last test, then the ones that no test uses. Open one to see the tests that used it."
        meta={pick === 'all' ? String(rows.length) : `${kept.length} of ${rows.length}`}
        actions={
          options.length > 1 ? (
            <Segmented<Pick>
              label="Controls to show"
              value={pick}
              options={options.map((p) => ({ value: p, label: pickLabel[p] }))}
              onChange={(p) => {
                const { only: _was, ...rest } = focus
                onFocus(p === 'all' ? rest : { ...rest, only: p })
              }}
            />
          ) : undefined
        }
      >
        <ul className="ui-folds">
          {listed.map((c) => (
            <Fold
              key={c.id}
              anchor={rowId(c.id)}
              open={c.id === chosen?.id}
              onToggle={() => choose(c.id, 'list')}
              head={<RowHead control={c} />}
            >
              <Detail
                control={c}
                map={map}
                to={toTest}
                toProblem={(id) => link({ tool: ACCESSIBILITY, problem: id })}
                title={(p) => textsOf(p).title}
              />
            </Fold>
          ))}
        </ul>
        {more}
      </Cell>
    </div>
  )
}

type HeadProps = {
  page: string
  row: ViewRow | undefined
  views: readonly ViewRow[]
  map: Answer | undefined
  to: TestLink
  back: string
  from: string
  onPage: (view: string) => void
}

const Head = ({ page, row, views, map, to, back, from, onPage }: HeadProps) => {
  const shared = map?.controls.filter((c) => c.shared).length ?? 0
  const facts = row
    ? [
        `${shareText(shareOf(row))} in use, ${row.used} of ${plural(row.controls, 'control')}`,
        row.fresh ? `${row.fresh} new, ${row.untested ?? 0} without a test` : '',
        row.problems === null ? 'no accessibility check' : plural(row.problems, 'accessibility problem'),
        shared > 0 ? `${shared} more on other views too` : '',
      ].filter(Boolean)
    : []
  const opened = (map?.opened ?? []).flatMap((i) => map?.tests[i] ?? [])
  return (
    <header className="e2e-head">
      <div className="e2e-head-bar ui-view-bar">
        <LinkButton href={back} icon="arrow-left">
          {from}
        </LinkButton>
        <h2 className={views.length > 1 ? 'visually-hidden' : 'e2e-title mono'}>{page}</h2>
        {views.length > 1 ? (
          <Picker
            label="View of the application"
            triggerName={`View of the application: ${page}`}
            triggerClassName="ui-view-pick"
            trigger={<ViewName view={page} />}
            options={views.map((v) => ({ value: v.view, text: v.view, hint: shareText(shareOf(v)) }))}
            value={page}
            searchable
            placeholder="Search views"
            onSelect={onPage}
          />
        ) : null}
      </div>
      <div className="e2e-sub muted">
        {facts.join(' · ') || '\u00a0'}
        {opened.length > 0 ? (
          <>
            {' · '}
            <Popover
              label={`Tests that open ${page}`}
              triggerName={null}
              triggerClassName="ui-link-trigger"
              trigger={`opened by ${plural(opened.length, 'test')}`}
            >
              {() => (
                <div className="ui-pop">
                  <TestList tests={opened} to={to} />
                </div>
              )}
            </Popover>
          </>
        ) : null}
      </div>
    </header>
  )
}

type ViewPageProps = SurfaceProps & { page: string; views: readonly ViewRow[] }

/** One view of the application: the map of its controls and, beside it, the list of them, where a control opens the tests that used it. */
export const ViewPage = ({ page, views, report, ...props }: ViewPageProps) => {
  const { run, focus, onFocus, link } = props
  const asked = useViewMap({ ...run, view: page })
  const map = asked.currentData
  const { page: _page, control: _control, only: _only, screen: _screen, ...list } = focus
  const back = link(list)
  const failed = asked.isError && !asked.reading
  const missing = failed && isNotFound(asked.error)
  const toTest: TestLink = (t) =>
    report?.runs.some((r) => r.framework === t.tool && r.tests.some((x) => x.id === t.id))
      ? link({ tool: t.tool, test: t.id })
      : null
  return (
    <>
      <Head
        page={page}
        row={map?.row ?? views.find((v) => v.view === page)}
        views={views}
        map={map}
        to={toTest}
        back={back}
        from={focus.list === 'controls' ? 'All controls' : 'All views'}
        onPage={(view) => onFocus({ ...list, page: view })}
      />
      {missing ? (
        <Cell title="Map" size="fill">
          <Empty title="No test of this run opened this view">
            <Button variant="secondary" onClick={() => onFocus(list)}>
              Show all views
            </Button>
          </Empty>
        </Cell>
      ) : map ? (
        <Frame {...props} map={map} toTest={toTest} />
      ) : (
        <div className="panel-frame ui-map-frame">
          <Unanswered asked={asked} title="Map" />
          {failed ? null : (
            <Cell title="Controls" size="fill" body="list">
              <div className="e2e-wait">
                <Skeleton lines={8} />
              </div>
            </Cell>
          )}
        </div>
      )}
    </>
  )
}
