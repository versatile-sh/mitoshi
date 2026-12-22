import { useMemo, useState, type PointerEvent } from 'react'
import { useElementSize } from '../../lib/chart/useElementSize'
import { ms } from '../e2e/derive'
import { stepText } from './compare'
import { actAt, frameAt, isBad, stripOf } from './model'
import { lanePaths, type Band, type Mark } from './tracks'
import type { Replay } from './types'
import { lackText } from './words'

const LANE_PX = 12
const QUIET: Band = { y: 4, h: 4 }
const LOUD: Band = { y: 1, h: 10 }
const STRIP_PX = 44
const LEAST_PLACE_PX = 40
const PREVIEW_PX = 224

type Lane = { name: string; bands: Band[]; tones: string[]; marks: Mark[] }

const lanesOf = ({ steps, requests, console: lines }: Replay, acts: readonly number[]): Lane[] => [
  {
    name: 'Steps',
    bands: [QUIET, LOUD],
    tones: ['is-step', 'is-bad'],
    marks: acts.flatMap((n) => {
      const s = steps[n - 1]
      return s ? [{ from: s.start_ms, to: s.end_ms, tone: s.error ? 1 : 0 }] : []
    }),
  },
  {
    name: 'Network',
    bands: [QUIET, LOUD],
    tones: ['is-quiet', 'is-bad'],
    marks: requests.map((r) => ({ from: r.at_ms, to: r.at_ms + r.duration_ms, tone: isBad(r) ? 1 : 0 })),
  },
  {
    name: 'Console',
    bands: [QUIET, QUIET, LOUD],
    tones: ['is-quiet', 'is-warn', 'is-bad'],
    marks: lines.map((l) => ({
      from: l.at_ms,
      to: l.at_ms,
      tone: l.level === 'error' ? 2 : l.level === 'warn' ? 1 : 0,
    })),
  },
]

const Lanes = ({ lanes, total, width }: { lanes: Lane[]; total: number; width: number }) => {
  const drawn = useMemo(
    () => lanes.map((l) => ({ ...l, paths: lanePaths(l.marks, l.bands, total, width) })),
    [lanes, total, width],
  )
  return (
    <>
      {drawn.map((l) => (
        <svg key={l.name} className="replay-lane" width={width} height={LANE_PX} aria-hidden>
          {l.paths.map((d, i) => (d ? <path key={i} d={d} className={l.tones[i]} /> : null))}
        </svg>
      ))}
    </>
  )
}

const Strip = ({
  replay,
  total,
  width,
  srcOf,
}: Pick<TimeLineProps, 'replay' | 'total' | 'srcOf'> & { width: number }) => {
  const first = replay.frames[0]
  const wide = first && first.height > 0 ? (STRIP_PX * first.width) / first.height : LEAST_PLACE_PX
  const places = Math.max(1, Math.round(width / Math.max(LEAST_PLACE_PX, wide)))
  const strip = useMemo(() => stripOf(replay.frames, total, places), [replay.frames, total, places])
  if (!first) return <span className="replay-lack">{lackText('frames', replay.tool)}</span>
  return (
    <span className="replay-strip">
      {width === 0
        ? null
        : strip.map((n, i) => <img key={i} src={srcOf(n)} alt="" decoding="async" draggable={false} />)}
    </span>
  )
}

export type TimeLineProps = {
  replay: Replay
  acts: readonly number[]
  total: number
  now: number
  said: string
  srcOf: (frame: number) => string
  onSeek: (ms: number) => void
}

type Hover = { x: number; at: number }

/** The time of a test from left to right: pictures of its screen, its steps, requests and console, and the present moment, which a drag moves. A failure is taller than what went well, so it needs no colour. */
export const TimeLine = ({ replay, acts, total, now, said, srcOf, onSeek }: TimeLineProps) => {
  const [{ w }, measure] = useElementSize()
  const [hover, setHover] = useState<Hover | null>(null)
  const lanes = useMemo(() => lanesOf(replay, acts), [replay, acts])
  const point = (e: PointerEvent<HTMLInputElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    const x = Math.min(r.width, Math.max(0, e.clientX - r.left))
    setHover({ x, at: Math.round((x / Math.max(1, r.width)) * total) })
  }
  const away = () => setHover(null)
  const step = hover ? replay.steps[actAt(replay.steps, acts, hover.at) - 1] : undefined
  const frame = hover ? frameAt(replay.frames, hover.at) : 0
  const half = Math.min(PREVIEW_PX, w) / 2
  return (
    <div className="replay-line">
      <span className="replay-line-names" aria-hidden>
        <span>Screen</span>
        {lanes.map((l) => (
          <span key={l.name}>{l.name}</span>
        ))}
      </span>
      <span className="replay-plot" ref={measure}>
        <Strip replay={replay} total={total} width={w} srcOf={srcOf} />
        <Lanes lanes={lanes} total={total} width={w} />
        <input
          type="range"
          className="replay-range"
          aria-label="Time line"
          aria-valuetext={said}
          min={0}
          max={total}
          step={1}
          value={Math.min(now, total)}
          onChange={(e) => onSeek(Number(e.currentTarget.value))}
          onPointerMove={point}
          onPointerDown={point}
          onPointerLeave={away}
          onPointerCancel={away}
        />
        {hover ? (
          <span
            className="replay-preview"
            style={{
              insetInlineStart: Math.min(w - half, Math.max(half, hover.x)),
              maxInlineSize: PREVIEW_PX,
            }}
          >
            {frame > 0 ? <img src={srcOf(frame)} alt="" draggable={false} /> : null}
            <span className="replay-preview-text">
              <span className="mono">{ms(hover.at)}</span> {step ? stepText(step) : ''}
            </span>
          </span>
        ) : null}
      </span>
    </div>
  )
}
