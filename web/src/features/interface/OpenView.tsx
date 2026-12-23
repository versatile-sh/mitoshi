import { useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react'
import type { RunKey } from '../../api/api'
import type { TestsFocus } from '../../app/route'
import { count, plural } from '../../lib/format'
import { scrollBehavior } from '../../lib/motion'
import { isNotFound } from '../../lib/problem'
import { Empty, Icon, Picker, Popover, RouteLink, Segmented, Tip } from '../../ui'
import { OpenHead } from '../e2e/OpenHead'
import { usePaged } from '../e2e/parts'
import {
  byNeed,
  layerText,
  markOf,
  placeText,
  roleText,
  ruleTexts,
  shareOf,
  shareText,
  viewTitle,
} from './derive'
import { controlName, ControlSigns, NewView } from './InterfaceLists'
import { useRunAccess, useViewMap } from './interfaceApi'
import { MOST_BOXES, OTHER, sceneOf, sizeText, type Scene } from './mapMath'
import { Fold, MarkKey, SeverityMark, StateMark, Unread, ViewAddress, type SurfaceProps } from './parts'
import { ACCESSIBILITY } from './sources'
import type { AccessProblem, MapControl, SurfaceTest, ViewMap as Answer, ViewRow } from './types'
import { MapKey, ViewMap } from './ViewMap'

const kept = ['all', 'unused', 'new', 'problems'] as const
type Kept = (typeof kept)[number]

const keptLabel: Record<Kept, string> = {
  all: 'All',
  unused: 'Not used',
  new: 'New',
  problems: 'Problems',
}

const passes: Record<Kept, (c: MapControl) => boolean> = {
  all: () => true,
  unused: (c) => c.tests === 0,
  new: (c) => c.state === 'new',
  problems: (c) => c.problems.length > 0,
}

const FEW_TESTS = 5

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

const codeFacts = new Set(['Leads to', 'Test id', 'Selector'])

const factsOf = (c: MapControl): [string, string][] => [
  ['Place', placeText(c)],
  ['Leads to', c.to],
  ['Test id', c.test_id],
  ['Selector', c.selector],
  ['Times on the view', c.count > 1 ? `up to ${count(c.count)}` : ''],
  ['State', c.off ? 'never enabled in front of a test' : ''],
]

type DetailProps = {
  control: MapControl
  map: Answer
  to: TestLink
  toProblem: (id: string) => string
  title: ProblemListProps['name']
}

const Detail = ({ control: c, map, to, toProblem, title }: DetailProps) => {
  const testsAt = (at: readonly number[]) => at.flatMap((i) => map.tests[i] ?? [])
  const problemsAt = (at: readonly number[]) => at.flatMap((i) => map.problems[i] ?? [])
  const used = testsAt(c.used_by)
  const saw = testsAt(map.opened)
  const left = saw.length - FEW_TESTS
  return (
    <>
      <dl className="ui-facts">
        {factsOf(c)
          .filter(([, value]) => value)
          .map(([key, value]) => (
            <div key={key}>
              <dt>{key}</dt>
              <dd className={codeFacts.has(key) ? 'mono' : ''}>{value}</dd>
            </div>
          ))}
      </dl>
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
            {left > 0 ? <p className="muted">and {plural(left, 'more test')}</p> : null}
          </>
        ) : null}
      </div>
    </>
  )
}

const RowHead = ({ control: c }: { control: MapControl }) => (
  <>
    <MarkKey mark={markOf(c)} />
    <span className="ui-fold-name">
      <span className="clip">{controlName(c)}</span>
      <span className="clip ln-quiet">{roleText(c.role)}</span>
    </span>
    <ControlSigns control={c} />
    {c.problems.length > 0 ? (
      <span className="ui-flag">
        <Icon name="alert" size={14} label={plural(c.problems.length, 'accessibility problem')} />
      </span>
    ) : null}
    <span className="ui-fold-end ln-quiet">{c.tests > 0 ? plural(c.tests, 'test') : ''}</span>
  </>
)

const rowId = (id: string): string => `control-${id}`

const layerName = (layer: string): string => {
  if (layer === OTHER) return 'Other states'
  return layer ? layerText(layer) : 'The page'
}

/** What is picked out on the open view: a control, the controls that count and the size of the window. */
export type Picked = Pick<TestsFocus, 'control' | 'only' | 'screen'>

type From = 'map' | 'list' | null

const inOneRow = (a: Element | null, b: Element | null): boolean =>
  a !== null && b !== null && a.getBoundingClientRect().top === b.getBoundingClientRect().top

/** Brings the chosen control in sight on the side that did not choose it; where the map lies over the list, only a choice on the map moves the page. */
const useFollow = (
  map: RefObject<HTMLElement | null>,
  list: RefObject<HTMLElement | null>,
  chosen: string | undefined,
) => {
  const from = useRef<From>(null)
  useEffect(
    function followChoice() {
      const by = from.current
      from.current = null
      if (!chosen) return
      const behavior = scrollBehavior()
      const beside = inOneRow(map.current, list.current)
      if (by === 'map' || (by === null && beside))
        document.getElementById(rowId(chosen))?.scrollIntoView({ block: 'start', behavior })
      if (by !== 'map' && beside)
        map.current
          ?.querySelector(`[data-control="${CSS.escape(chosen)}"]`)
          ?.scrollIntoView({ block: 'center', behavior })
    },
    [chosen, list, map],
  )
  return (by: From) => {
    from.current = by
  }
}

type ScenePickersProps = {
  scene: Scene
  map: Answer
  onLayer: (layer: string) => void
  onScreen: (screen: string) => void
}

const ScenePickers = ({ scene, map, onLayer, onScreen }: ScenePickersProps) => (
  <>
    {scene.layers.length > 1 ? (
      <Picker
        label="Layer of the page"
        triggerName={`Layer of the page: ${layerName(scene.layer)}`}
        triggerClassName="chip-btn"
        trigger={<span className="chip-value clip">{layerName(scene.layer)}</span>}
        options={scene.layers.map((l) => ({ value: l, text: layerName(l) }))}
        value={scene.layer}
        onSelect={onLayer}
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
        onSelect={onScreen}
      />
    ) : null}
  </>
)

const MapInfo = ({ size }: { size: string | null }) => (
  <Tip
    tip={`The controls in their places, as wide and as tall as the browser drew them${size ? ` in a window of ${size}` : ''}, at the moment when a test had the most of them in front of it. What stood there at other times, in a dialog or in a menu is a layer of its own. The arrow keys go from one box to the next and Enter chooses it.`}
    placement="below"
  >
    <Icon name="info" size={14} label="About the map" />
  </Tip>
)

type BodyProps = {
  run: RunKey
  map: Answer
  picked: Picked
  onPick: (next: Picked) => void
  link: SurfaceProps['link']
  toTest: TestLink
}

const Body = ({ run, map, picked, onPick, link, toTest }: BodyProps) => {
  const mapPart = useRef<HTMLElement>(null)
  const listPart = useRef<HTMLElement>(null)
  const [layer, setLayer] = useState<string | null>(null)
  const { control, only, screen } = picked
  const rows = useMemo(() => byNeed(map.controls), [map])
  const scene = useMemo(() => sceneOf(map, { screen, layer, control }), [map, screen, layer, control])
  const chosen = map.controls.find((c) => c.id === control)
  const follow = useFollow(mapPart, listPart, chosen?.id)
  const rules = useRunAccess(run, map.problems.length === 0).currentData?.rules
  const textsOf = useMemo(() => ruleTexts(rules ?? []), [rules])
  const options = kept.filter((k) => k === 'all' || map.controls.some(passes[k]))
  const pick = options.find((k) => k === only) ?? 'all'
  const strong = rows.filter(passes[pick])
  const { shown, more } = usePaged(strong, 'Choose a box of the map to see its control here.')
  const listed = chosen && !shown.includes(chosen) ? [chosen, ...shown] : shown
  const still: Picked = { ...(only ? { only } : {}), ...(screen ? { screen } : {}) }
  const choose = (id: string, by: From) => {
    follow(by)
    setLayer(id === control ? (scene?.layer ?? null) : null)
    onPick(id === control ? still : { ...still, control: id })
  }
  return (
    <div className="ui-view">
      <section ref={mapPart} id="interface-map" className="ui-view-part" aria-label="Map of the view">
        <div className="ui-view-bar">
          <MapKey problems={map.problems.some((p) => !p.review)} />
          <MapInfo size={scene && map.screens.length === 1 ? sizeText(scene.screen.viewport) : null} />
          <span className="ui-view-tools">
            {scene ? (
              <ScenePickers
                scene={scene}
                map={map}
                onLayer={(l) => {
                  setLayer(l)
                  if (chosen && scene.home !== l) onPick(still)
                }}
                onScreen={(s) => {
                  const stays = chosen?.places.some((p) => String(p.screen) === s)
                  onPick({ ...still, screen: s, ...(chosen && stays ? { control: chosen.id } : {}) })
                }}
              />
            ) : null}
          </span>
        </div>
        <div className="ui-view-scroll is-map">
          {scene && scene.drawn.length > 0 ? (
            <ViewMap
              key={`${map.view} ${scene.screen.screen} ${scene.layer}`}
              label={`Controls of ${map.view}`}
              scene={scene}
              chosen={chosen?.id}
              kept={pick === 'all' ? null : new Set(strong.map((c) => c.id))}
              onChoose={(id) => choose(id, 'map')}
            />
          ) : (
            <Empty title="Nothing to draw">No control of this view had a place on the page.</Empty>
          )}
          {scene && scene.left > 0 ? (
            <p className="e2e-more muted">
              The map draws the first {count(MOST_BOXES)} controls. The list has every one.
            </p>
          ) : null}
        </div>
      </section>
      <section ref={listPart} id="interface-list" className="ui-view-part" aria-label="Controls of the view">
        <div className="ui-view-bar">
          {options.length > 1 ? (
            <Segmented<Kept>
              label="Controls to show"
              value={pick}
              options={options.map((k) => ({ value: k, label: keptLabel[k] }))}
              onChange={(k) => {
                const { only: _was, ...rest } = picked
                onPick(k === 'all' ? rest : { ...rest, only: k })
              }}
            />
          ) : null}
          <span className="ui-view-count muted">
            {pick === 'all'
              ? plural(rows.length, 'control')
              : `${count(strong.length)} of ${count(rows.length)}`}
          </span>
        </div>
        <div className="ui-view-scroll">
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
        </div>
      </section>
    </div>
  )
}

const factsOfView = (row: ViewRow | undefined, shared: number): string =>
  row
    ? [
        `${row.used} of ${plural(row.controls, 'control')} in use, ${shareText(shareOf(row))}`,
        row.fresh ? `${row.fresh} new, ${row.untested ?? 0} without a test` : '',
        shared > 0 ? `${plural(shared, 'more control')} that other views have too` : '',
        row.problems === null ? 'no accessibility check' : plural(row.problems, 'accessibility problem'),
      ]
        .filter(Boolean)
        .join(' · ')
    : ''

type OpenViewProps = Pick<SurfaceProps, 'run' | 'report' | 'link'> & {
  view: string
  row: ViewRow | undefined
  picked: Picked
  onPick: (next: Picked) => void
  onClose?: (() => void) | undefined
  from?: ReactNode
}

/** One view of the application, beside the list it is in: the map of its controls and the list of them, where a control opens the tests that used it. A list over many runs says `from` which one it is. */
export const OpenView = ({ view, row, picked, onPick, onClose, run, report, link, from }: OpenViewProps) => {
  const asked = useViewMap({ ...run, view })
  const map = asked.currentData
  const missing = asked.isError && !asked.reading && isNotFound(asked.error)
  const opened = (map?.opened ?? []).flatMap((i) => map?.tests[i] ?? [])
  const toTest: TestLink = (t) =>
    report?.runs.some((r) => r.framework === t.tool && r.tests.some((x) => x.id === t.id))
      ? link({ tool: t.tool, test: t.id })
      : null
  const known = map?.row ?? row
  return (
    <div className="e2e-one">
      <OpenHead
        name={<h2 className="e2e-title">{viewTitle(view)}</h2>}
        marks={known?.state === 'new' ? <NewView view={known} /> : undefined}
        place={
          <span className="ui-place">
            <span className="mono">
              <ViewAddress view={view} />
            </span>
            <span>{factsOfView(known, map?.controls.filter((c) => c.shared).length ?? 0) || '\u00a0'}</span>
          </span>
        }
        tools={
          opened.length > 0 ? (
            <Popover
              label={`Tests that open ${view}`}
              triggerName={null}
              placement="end"
              trigger={`Opened by ${plural(opened.length, 'test')}`}
            >
              {() => (
                <div className="ui-pop">
                  <TestList tests={opened} to={toTest} />
                </div>
              )}
            </Popover>
          ) : null
        }
        closeLabel="Close the view"
        onClose={onClose}
      >
        {from}
      </OpenHead>
      {missing ? (
        <Empty title="No test of this run opened this view">
          Choose one of the list. A view gets its place there when a test opens it.
        </Empty>
      ) : map ? (
        <Body run={run} map={map} picked={picked} onPick={onPick} link={link} toTest={toTest} />
      ) : (
        <Unread asked={asked} />
      )}
    </div>
  )
}
