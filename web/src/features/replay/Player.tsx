import { useState } from 'react'
import { ClipText } from '../fleet/ClipText'
import { ms } from '../e2e/derive'
import { Button, Cell, Icon, Segmented } from '../../ui'
import { stepText } from './compare'
import { pageAt } from './model'
import { partUrl, type ReplayKey } from './replayApi'
import { Stage, type Sheet } from './Stage'
import { TimeLine } from './TimeLine'
import type { Replay, Spot } from './types'
import { lackText } from './words'

const sides = [
  { value: 'before', label: 'Before' },
  { value: 'after', label: 'After' },
] as const

/** One attempt on the stage: its recording, what it is called, and where it stands. */
export type Act = { replay: Replay; key: ReplayKey; name: string; spot: Spot }

const sheetOf = ({ replay, key, spot }: Act): Sheet | null => {
  const n = pageAt(replay.steps, spot)
  const page = replay.pages[n - 1]
  if (!page) return null
  return {
    url: partUrl(key, 'page', n),
    width: page.width,
    height: page.height,
    point:
      spot.before || replay.steps[spot.step - 1]?.before === n
        ? (replay.steps[spot.step - 1]?.point ?? null)
        : null,
  }
}

const whyNoPage = ({ replay, name, spot }: Act): string => {
  if (replay.missing.includes('pages')) return lackText('pages', replay.tool)
  if (replay.steps.length === 0) return lackText('steps', replay.tool)
  if (spot.step === 0) return `This step is not in ${name}.`
  return 'No page was open at this step.'
}

const labelOf = ({ replay, spot }: Act): string => {
  const s = replay.steps[spot.step - 1]
  return `Page ${spot.before ? 'before' : 'after'} step ${spot.step}${s ? `, ${stepText(s)}` : ''}`
}

export type PlayerProps = {
  act: Act
  other: Act | null
  acts: readonly number[]
  total: number
  now: number
  step: number
  playing: boolean
  onSide: (before: boolean) => void
  onStep: (by: 1 | -1) => void
  onPlay: () => void
  onSeek: (ms: number) => void
}

/** The page of the test at a step, what the step was, and the time line under both. With a second attempt its page at the same step stands beside. */
export const Player = ({
  act,
  other,
  acts,
  total,
  now,
  step: current,
  playing,
  onSide,
  onStep,
  onPlay,
  onSeek,
}: PlayerProps) => {
  const [actual, setActual] = useState(false)
  const { replay, spot } = act
  const step = replay.steps[current - 1]
  const page = replay.pages[pageAt(replay.steps, spot) - 1]
  const first = acts[0] ?? 0
  const last = acts.at(-1) ?? 0
  const text = step ? stepText(step) : 'No step'
  return (
    <Cell
      id="replay-page"
      title="Page"
      size="fill"
      meta={
        page ? (
          <ClipText className="replay-url" tip={`${page.url}, ${page.width} × ${page.height}`}>
            {step?.near ? `${page.url} (kept from an earlier step)` : page.url}
          </ClipText>
        ) : undefined
      }
      menu={{ data: { step, page } }}
      actions={
        <>
          <Button variant="ghost" aria-pressed={actual} onClick={() => setActual(!actual)}>
            {actual ? 'Fit' : 'Actual size'}
          </Button>
          <Segmented
            label="Page before or after the step"
            value={spot.before ? 'before' : 'after'}
            options={[...sides]}
            onChange={(v) => onSide(v === 'before')}
          />
        </>
      }
    >
      <div className="replay-player">
        <div className="replay-stages">
          <div className={other ? 'replay-figures is-pair' : 'replay-figures'}>
            {[act, ...(other ? [other] : [])].map((a) => (
              <figure key={a.key.media} className="replay-figure">
                {other ? <figcaption className="replay-tag">{a.name}</figcaption> : null}
                <Stage sheet={sheetOf(a)} label={labelOf(a)} actual={actual} why={whyNoPage(a)} />
              </figure>
            ))}
          </div>
        </div>
        <div className="replay-bar">
          <span className="replay-keys" role="group" aria-label="Playback">
            <Button
              variant="ghost"
              icon="arrow-left"
              aria-label="Previous step"
              aria-keyshortcuts="ArrowLeft"
              disabled={current <= first}
              onClick={() => onStep(-1)}
            />
            <Button
              variant="secondary"
              icon={playing ? 'pause' : 'play'}
              aria-label={playing ? 'Pause' : 'Play'}
              aria-keyshortcuts="Space"
              onClick={onPlay}
            />
            <Button
              variant="ghost"
              icon="arrow-right"
              aria-label="Next step"
              aria-keyshortcuts="ArrowRight"
              disabled={current >= last}
              onClick={() => onStep(1)}
            />
          </span>
          <span className="replay-clock mono">
            {ms(now)} <span className="muted">of {ms(total)}</span>
          </span>
          <span className="replay-step" aria-live={playing ? 'off' : 'polite'}>
            {step?.error ? (
              <span className="status-icon tone-danger" role="img" aria-label="Failed">
                <Icon name="x" />
              </span>
            ) : null}
            <ClipText className="replay-step-text">{text}</ClipText>
          </span>
        </div>
        <TimeLine
          replay={replay}
          acts={acts}
          total={total}
          now={now}
          said={`${ms(now)}, ${text}`}
          srcOf={(n) => partUrl(act.key, 'frame', n)}
          onSeek={onSeek}
        />
      </div>
    </Cell>
  )
}
