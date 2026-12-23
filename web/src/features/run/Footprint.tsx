import { useCallback, useId, useState } from 'react'
import { useChartSource } from '../../lib/chart/source'
import { useElementSize } from '../../lib/chart/useElementSize'
import { bytes, clock, pct } from '../../lib/format'
import type { Sample, StepView } from '../../model/types'
import { Tip } from '../../ui'
import { GuidedEmpty, NoSamples } from '../onboarding/empty'
import { SAMPLER_DOCS } from './RunStats'
import './parts.css'

const FALLBACK_W = 600
const MIN_W = 240
const H = 200
const PAD = { t: 10, r: 8, b: 20, l: 30 }

type Pt = { x: number; cpu: number; mem: number; io: number; s: Sample }

const LEGEND = [
  { key: 'cpu', name: 'CPU', tip: 'How busy the processors were' },
  { key: 'mem', name: 'memory', tip: 'How much of the memory of the machine was in use' },
  {
    key: 'io',
    name: 'waiting for the disk',
    tip: 'How much of the time the processors did nothing but wait for the disk (I/O wait)',
  },
  {
    key: 'limit',
    name: '90%, nearly full',
    tip: 'From here on work starts to wait for the machine (the saturation line)',
  },
]

export const Footprint = ({
  samples,
  steps,
  hasSampler,
}: {
  samples: Sample[]
  steps: StepView[]
  hasSampler: boolean
}) => {
  const id = useId()
  const [hover, setHover] = useState<number | null>(null)
  const [box, measure] = useElementSize('footprint')
  const describe = useChartSource(() => ({
    label: 'CPU, memory and waiting for the disk',
    columns: [
      { label: 'Time', kind: 'time' },
      { label: 'CPU', kind: 'percent' },
      { label: 'Memory', kind: 'percent' },
      { label: 'Waiting for the disk', kind: 'percent' },
    ],
    rows: samples.map((s) => [
      Date.parse(s.t),
      s.cpu_pct,
      s.mem_total > 0 ? (100 * s.mem_used) / s.mem_total : 0,
      s.cpu_iowait,
    ]),
  }))
  const figure = useCallback(
    (el: HTMLElement | null) => {
      const undo = describe(el)
      const stop = measure(el)
      return () => {
        stop?.()
        undo?.()
      }
    },
    [describe, measure],
  )
  const W = box.w > 0 ? Math.max(MIN_W, box.w) : FALLBACK_W
  if (!hasSampler) return <NoSamples />
  if (samples.length < 2)
    return (
      <GuidedEmpty
        title="Waiting for samples"
        why="The sampler reports every few seconds."
        action={{ kind: 'link', href: SAMPLER_DOCS, label: 'Read the sampler docs', external: true }}
      />
    )
  const t0 = Date.parse(samples[0]?.t ?? '')
  const t1 = Date.parse(samples[samples.length - 1]?.t ?? '')
  const span = Math.max(1, t1 - t0)
  const iw = W - PAD.l - PAD.r
  const ih = H - PAD.t - PAD.b
  const X = (t: number) => PAD.l + ((t - t0) / span) * iw
  const Y = (v: number) => PAD.t + ih - (Math.max(0, Math.min(100, v)) / 100) * ih
  const pts: Pt[] = samples.map((s) => ({
    x: X(Date.parse(s.t)),
    cpu: s.cpu_pct,
    mem: s.mem_total > 0 ? (100 * s.mem_used) / s.mem_total : 0,
    io: s.cpu_iowait,
    s,
  }))
  const line = (k: 'cpu' | 'mem' | 'io') =>
    pts.map((p, i) => `${i ? 'L' : 'M'}${p.x.toFixed(1)},${Y(p[k]).toFixed(1)}`).join('')
  const area = (k: 'cpu' | 'mem') =>
    `${line(k)}L${pts[pts.length - 1]?.x.toFixed(1)},${PAD.t + ih}L${pts[0]?.x.toFixed(1)},${PAD.t + ih}Z`
  const bands = steps
    .filter((s) => s.started_at)
    .map((s) => {
      const a = X(Date.parse(s.started_at ?? ''))
      const b = s.completed_at ? X(Date.parse(s.completed_at)) : X(t1)
      return { s, a: Math.max(PAD.l, a), b: Math.min(W - PAD.r, b) }
    })
    .filter((b) => b.b - b.a > 0.5)
  const h = hover !== null ? pts[hover] : undefined
  const onMove = (e: React.PointerEvent<SVGSVGElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    const x = ((e.clientX - r.left) / r.width) * W
    let best = 0
    for (let i = 1; i < pts.length; i++)
      if (Math.abs((pts[i]?.x ?? 0) - x) < Math.abs((pts[best]?.x ?? 0) - x)) best = i
    setHover(best)
  }
  const hoverStep = h ? bands.find((b) => h.x >= b.a && h.x <= b.b)?.s : undefined
  return (
    <figure ref={figure} className="fp-chart">
      <svg
        viewBox={`0 0 ${W} ${H}`}
        height={H}
        role="img"
        aria-label="CPU, memory and waiting for the disk over the job, with step boundaries"
        onPointerMove={onMove}
        onPointerLeave={() => setHover(null)}
      >
        <defs>
          {(['mem', 'cpu'] as const).map((key) => (
            <linearGradient key={key} id={`${id}-${key}-fill`} className={`fp-${key}`} x2="0" y2="1">
              <stop stopColor="currentColor" stopOpacity=".42" />
              <stop offset="1" stopColor="currentColor" stopOpacity=".02" />
            </linearGradient>
          ))}
        </defs>
        {bands.map((b, i) => (
          <rect
            key={b.s.number}
            x={b.a}
            y={PAD.t}
            width={b.b - b.a}
            height={ih}
            className={`fp-band${i % 2 ? ' is-odd' : ''}${b.s.footprint?.saturation ? ` is-sat-${b.s.footprint.saturation}` : ''}`}
          />
        ))}
        {[0, 50, 100].map((v) => (
          <g key={v}>
            <line x1={PAD.l} x2={W - PAD.r} y1={Y(v)} y2={Y(v)} className="fp-grid" />
            <text x={PAD.l - 6} y={Y(v) + 3} className="fp-tick" textAnchor="end">
              {v}%
            </text>
          </g>
        ))}
        <path d={area('mem')} fill={`url(#${id}-mem-fill)`} />
        <path d={area('cpu')} fill={`url(#${id}-cpu-fill)`} />
        <g className="fp-line fp-limit">
          <line id={`${id}-limit`} x1={PAD.l} x2={W - PAD.r} y1={Y(90)} y2={Y(90)} />
          <use href={`#${id}-limit`} />
        </g>
        {(['mem', 'cpu', 'io'] as const).map((key) => (
          <g key={key} className={`fp-line fp-${key}`}>
            <path id={`${id}-${key}`} d={line(key)} />
            <use href={`#${id}-${key}`} />
          </g>
        ))}
        <text x={PAD.l} y={H - 4} className="fp-tick">
          {clock(samples[0]?.t ?? '')}
        </text>
        <text x={W - PAD.r} y={H - 4} className="fp-tick" textAnchor="end">
          {clock(samples[samples.length - 1]?.t ?? '')}
        </text>
        {h ? (
          <g>
            <line x1={h.x} x2={h.x} y1={PAD.t} y2={PAD.t + ih} className="fp-cursor" />
            <circle cx={h.x} cy={Y(h.cpu)} r={3} className="fp-dot-cpu" />
            <circle cx={h.x} cy={Y(h.mem)} r={3} className="fp-dot-mem" />
          </g>
        ) : null}
      </svg>
      <figcaption className="fp-legend">
        {h ? (
          <span className="fp-readout">
            <span className="fp-readout-head">
              <span className="mono">{clock(h.s.t)}</span>
              {hoverStep ? <span className="fp-readout-step">{hoverStep.name}</span> : null}
            </span>
            <span className="fp-readout-values mono">
              <span>
                <i className="swatch swatch-cpu" /> CPU {pct(h.cpu)}
              </span>
              <span>
                <i className="swatch swatch-mem" /> memory {bytes(h.s.mem_used)} ({pct(h.mem)})
              </span>
              <span>
                <i className="swatch swatch-io" /> waiting for the disk {pct(h.io, 1)}
              </span>
              {h.s.top?.[0] ? <span className="fp-readout-top">busiest program {h.s.top[0].name}</span> : null}
            </span>
          </span>
        ) : (
          LEGEND.map(({ key, name, tip }) => (
            <Tip key={key} tip={tip}>
              <i className={`swatch swatch-${key}`} /> {name}
            </Tip>
          ))
        )}
      </figcaption>
    </figure>
  )
}
