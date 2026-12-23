import { useMemo, type ReactNode } from 'react'
import { atStep, type ReplayFocus, type ReplayPane } from '../../app/replayFocus'
import { count as countText } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { Cell, Note, Tabs, tabIds, type TabItem } from '../../ui'
import { badRequests, consoleErrors, differencesOf, pairSteps } from './compare'
import { ConsoleList } from './ConsoleList'
import { Differences } from './Differences'
import { ErrorView } from './ErrorView'
import { actAt, actsOf, momentsOf, openingStep, spotAt, stepBy, totalOf } from './model'
import { NetworkList } from './NetworkList'
import { useNow, usePaced, usePlay, useReplayKeys } from './playback'
import { Player } from './Player'
import type { ReplayKey } from './replayApi'
import { SourceView } from './SourceView'
import { Steps } from './Steps'
import type { Replay, Spot } from './types'
import { cutText } from './words'

const BASE = 'replay'
const PAGE_EVERY_MS = 120

const paneName: Record<ReplayPane, string> = {
  steps: 'Steps',
  differences: 'Differences',
  error: 'Error',
  console: 'Console',
  network: 'Network',
  source: 'Source',
}

const tab = (value: ReplayPane, count?: number): TabItem<ReplayPane> => ({
  value,
  label: paneName[value],
  count,
})

/** A recording with what serves it and what its attempt is called. */
export type Recorded = { replay: Replay; key: ReplayKey; name: string }

const StepsPane = ({
  replay,
  step,
  onStep,
}: {
  replay: Replay
  step: number
  onStep: (n: number) => void
}) => (
  <div className="replay-list">
    {replay.cut.includes('steps') ? <Note icon="info">{cutText('steps', replay.steps.length)}</Note> : null}
    <Steps replay={replay} step={step} onStep={onStep} />
  </div>
)

type PanesProps = {
  value: ReplayPane
  tabs: TabItem<ReplayPane>[]
  onChange: (pane: ReplayPane) => void
  children: ReactNode
}

const Panes = ({ value, tabs, onChange, children }: PanesProps) => {
  const ids = tabIds(BASE, value)
  return (
    <section className="cell replay-panes" data-panel-size="fill" aria-label="Details">
      <header className="cell-head">
        <Tabs label="Details of the replay" base={BASE} value={value} tabs={tabs} onChange={onChange} />
      </header>
      <div className="cell-body">
        <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="replay-pane" key={value}>
          {children}
        </div>
      </div>
    </section>
  )
}

export type ViewerProps = {
  main: Recorded
  other: Recorded | null
  focus: ReplayFocus
  onFocus: (change: (now: ReplayFocus) => ReplayFocus) => void
}

/** A test as a film that a person steps through: the page at each step over the time line, and beside it the steps, the error, the console, the network and the source, all at the same moment. */
export const Viewer = ({ main, other, focus, onFocus }: ViewerProps) => {
  const { replay, key, name } = main
  const { steps } = replay
  const roomy = useMedia('(min-width: 80rem) and (min-height: 50rem)')
  const acts = useMemo(() => actsOf(steps), [steps])
  const moments = useMemo(() => momentsOf(steps, acts), [steps, acts])
  const total = useMemo(() => totalOf(replay), [replay])
  const [now, setNow] = useNow({
    steps,
    asked: focus,
    open: (step) => openingStep(replay, step),
    write: ({ step, before }) => onFocus((f) => atStep(f, step, before)),
  })
  const { playing, toggle, stop } = usePlay(moments, now, setNow)

  const goTo = (spot: Spot & { at?: number }) => {
    stop()
    setNow(spot)
  }
  const toStep = (step: number) => goTo({ step, before: false })
  const seek = (ms: number) => goTo({ ...spotAt(steps, acts, ms), at: ms })
  const by = (way: 1 | -1) => toStep(stepBy(acts, now.step, way))
  useReplayKeys({
    ArrowLeft: () => by(-1),
    ArrowRight: () => by(1),
    Home: () => toStep(acts[0] ?? 0),
    End: () => toStep(acts.at(-1) ?? 0),
    ' ': toggle,
    b: () => goTo({ step: now.step, before: !now.before }),
  })

  const pair = useMemo(() => (other ? pairSteps(steps, other.replay.steps) : []), [steps, other])
  const differences = useMemo(
    () =>
      other
        ? differencesOf(replay, other.replay, (at) => actAt(steps, acts, at), other.name.toLowerCase())
        : [],
    [replay, other, steps, acts],
  )

  const spot = usePaced(`${now.step}${now.before ? 'b' : ''}`, PAGE_EVERY_MS)
  const drawn: Spot = { step: parseInt(spot, 10), before: spot.endsWith('b') }

  const problems = useMemo(() => ({ console: consoleErrors(replay), network: badRequests(replay) }), [replay])
  const tabs = [
    ...(roomy ? [] : [tab('steps')]),
    ...(other ? [tab('differences', differences.length)] : []),
    tab('error'),
    tab('console', problems.console),
    tab('network', problems.network),
    tab('source'),
  ]
  const opening: ReplayPane = roomy
    ? replay.failed > 0 || replay.errors.length > 0
      ? 'error'
      : 'console'
    : 'steps'
  const pane = tabs.find((t) => t.value === focus.pane)?.value ?? opening

  const content: Record<ReplayPane, () => ReactNode> = {
    steps: () => <StepsPane replay={replay} step={now.step} onStep={toStep} />,
    differences: () => (
      <Differences
        items={differences}
        name={other?.name.toLowerCase() ?? ''}
        onPick={(d) => goTo({ step: d.step, before: false })}
      />
    ),
    error: () => <ErrorView replay={replay} step={now.step} onStep={toStep} />,
    console: () => <ConsoleList replay={replay} now={now.at} onSeek={seek} />,
    network: () => <NetworkList replay={replay} now={now.at} total={total} onSeek={seek} />,
    source: () => <SourceView replay={replay} source={key} step={now.step} />,
  }

  return (
    <div className="panel-frame fill-host replay-frame">
      <Player
        act={{ replay, key, name, spot: drawn }}
        other={
          other
            ? {
                replay: other.replay,
                key: other.key,
                name: other.name,
                spot: { step: pair[drawn.step - 1] ?? 0, before: drawn.before },
              }
            : null
        }
        acts={acts}
        total={total}
        now={now.at}
        step={now.step}
        playing={playing}
        onSide={(before) => goTo({ step: now.step, before })}
        onStep={by}
        onPlay={toggle}
        onSeek={seek}
      />
      <div className="replay-side">
        {roomy ? (
          <Cell title="Steps" size="fill" meta={`${countText(now.step)} of ${countText(steps.length)}`}>
            <StepsPane replay={replay} step={now.step} onStep={toStep} />
          </Cell>
        ) : null}
        <Panes value={pane} tabs={tabs} onChange={(p) => onFocus((f) => ({ ...f, pane: p }))}>
          {content[pane]()}
        </Panes>
      </div>
    </div>
  )
}
