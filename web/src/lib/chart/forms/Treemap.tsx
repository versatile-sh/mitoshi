import { useMemo, useRef, useState, type FocusEvent, type KeyboardEvent, type PointerEvent } from 'react'
import { go } from '../../../app/navigate'
import { fitText, textWidth, useFonts } from '../textWidth'
import { stepTarget } from '../keys'
import { useChartSource } from '../source'
import { useElementSize } from '../useElementSize'
import { lerp, useMorph } from '../useMorph'
import { ChartTip } from './ChartTip'
import { exact } from './exact'
import type { Box } from './squarify'
import { treemapSource } from './sources'
import { isRest, tileAt, tilesOf, type Tile } from './treemapLayout'
import type { TreemapProps } from './types'
import { Vacant } from './Vacant'
import { focusedByKeyboard } from '../../keyboardFocus'
import './forms.css'

const NAME_FONT = "600 12px 'Noto Sans'"
const VALUE_FONT = "11px 'JetBrains Mono'"
const PAD = 7
const LINE = 15

type Shown = { tiles: Tile[]; w: number; h: number }

const still = (a: Box, b: Box): boolean =>
  Math.abs(a.x - b.x) + Math.abs(a.y - b.y) + Math.abs(a.w - b.w) + Math.abs(a.h - b.h) < 0.5

const originOf = (shown: Shown | null, next: Shown): Shown | null => {
  if (!shown || shown.w !== next.w || shown.h !== next.h) return null
  const was = new Map(shown.tiles.map((t) => [t.id, t.box]))
  const tiles = next.tiles.map((t) => {
    const box = was.get(t.id) ?? { x: t.box.x + t.box.w / 2, y: t.box.y + t.box.h / 2, w: 0, h: 0 }
    return { ...t, box }
  })
  return tiles.every((t, i) => still(t.box, next.tiles[i]!.box)) ? null : { ...next, tiles }
}

const mix = (from: Shown, to: Shown, k: number): Shown => ({
  ...to,
  tiles: to.tiles.map((t, i) => {
    const a = from.tiles[i]?.box ?? t.box
    const b = t.box
    return {
      ...t,
      box: { x: lerp(a.x, b.x, k), y: lerp(a.y, b.y, k), w: lerp(a.w, b.w, k), h: lerp(a.h, b.h, k) },
    }
  }),
})

const inner = (b: Box): { width: number; height: number } => ({
  width: Math.max(0, b.w - 2),
  height: Math.max(0, b.h - 2),
})

const Tag = ({ tile, text }: { tile: Tile; text: string }) => {
  const room = tile.box.w - PAD * 2
  const name = tile.box.h >= LINE + 6 ? fitText(tile.label, room, NAME_FONT) : ''
  const beside = tile.group ? textWidth(name, NAME_FONT) + PAD : 0
  const fits =
    name !== '' && (tile.group || tile.box.h >= LINE * 2 + 8) && textWidth(text, VALUE_FONT) <= room - beside
  return (
    <>
      {name ? (
        <text className="ch-tile-name" x={PAD} y={LINE}>
          {name}
        </text>
      ) : null}
      {fits ? (
        <text
          className="ch-tile-value"
          {...(tile.group
            ? { x: tile.box.w - PAD, y: LINE, textAnchor: 'end' as const }
            : { x: PAD, y: LINE * 2 })}
        >
          {text}
        </text>
      ) : null}
    </>
  )
}

/** A whole cut into boxes as large as their share, with one level of groups; hover, tap or the arrow keys read a box and a click opens it. */
export const Treemap = (props: TreemapProps) => {
  const { label, kind, nodes, onPick } = props
  const figure = useChartSource(() => treemapSource(props))
  useFonts()
  const [plot, plotRef] = useElementSize()
  const [at, setAt] = useState<string | null>(null)
  const groups = useRef(new Map<string, SVGGElement>())
  const shown = useMemo<Shown>(
    () => ({ tiles: tilesOf(nodes, plot.w, plot.h), w: plot.w, h: plot.h }),
    [nodes, plot],
  )
  const { tiles } = shown
  const whole = tiles.reduce((sum, t) => (t.within ? sum : sum + t.value), 0)
  const index = tiles.findIndex((t) => t.id === at)
  const hit = tiles[index]
  const ready = plot.w > 0 && plot.h > 0

  useMorph(shown, {
    origin: originOf,
    mix,
    paint: (now) => {
      for (const t of now.tiles) {
        const g = groups.current.get(t.id)
        const { width, height } = inner(t.box)
        g?.setAttribute('transform', `translate(${t.box.x.toFixed(1)} ${t.box.y.toFixed(1)})`)
        g?.firstElementChild?.setAttribute('width', width.toFixed(1))
        g?.firstElementChild?.setAttribute('height', height.toFixed(1))
      }
    },
  })

  const share = (t: Tile): string => `${exact('percent', (t.value / Math.max(1e-9, whole)) * 100)} of all`
  const open = (t: Tile | undefined): void => {
    if (!t || isRest(t.id)) return
    if (t.to) go(t.to)
    else onPick?.(t.id)
  }
  const read = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    setAt(tiles[tileAt(tiles, e.clientX - box.left, e.clientY - box.top)]?.id ?? null)
  }
  const keys = (e: KeyboardEvent<HTMLElement>): void => {
    if (e.key === 'Escape') {
      setAt(null)
      return
    }
    if (e.key === 'Enter' && hit) {
      e.preventDefault()
      open(hit)
      return
    }
    const key = e.key === 'ArrowDown' ? 'ArrowRight' : e.key === 'ArrowUp' ? 'ArrowLeft' : e.key
    const next = stepTarget(key, index, tiles.length)
    if (next === null) return
    e.preventDefault()
    setAt(tiles[next]?.id ?? null)
  }
  const opens = onPick !== undefined || tiles.some((t) => t.to)
  const middle = hit ? hit.box.y + hit.box.h / 2 : 0
  return (
    <figure className="ch ch-treemap" ref={figure}>
      <div
        ref={plotRef}
        className={`chart-plot${opens && hit && !isRest(hit.id) ? ' is-pickable' : ''}`}
        role="group"
        tabIndex={0}
        aria-label={`${label}, ${tiles.length} parts. Arrow keys read each part${opens ? ', Enter opens it' : ''}.`}
        onPointerMove={read}
        onPointerDown={read}
        onPointerLeave={() => setAt(null)}
        onClick={() => open(hit)}
        onKeyDown={keys}
        onFocus={(e: FocusEvent<HTMLDivElement>) => {
          if (focusedByKeyboard(e.currentTarget)) setAt(tiles[0]?.id ?? null)
        }}
        onBlur={() => setAt(null)}
      >
        {ready ? (
          <svg className="chart-svg" width={plot.w} height={plot.h} aria-hidden>
            {tiles.map((t) => (
              <g
                key={t.id}
                ref={(el) => {
                  if (el) groups.current.set(t.id, el)
                  else groups.current.delete(t.id)
                }}
                className={`ch-tile${t.group ? ' is-group' : ''}${t.id === at ? ' is-at' : ''}`}
                transform={`translate(${t.box.x.toFixed(1)} ${t.box.y.toFixed(1)})`}
                style={{ ['--c' as string]: t.color }}
              >
                <rect {...inner(t.box)} rx={3} />
                <Tag tile={t} text={exact(kind, t.value)} />
              </g>
            ))}
          </svg>
        ) : null}
        <Vacant when={ready && tiles.length === 0}>No data in this range</Vacant>
        {ready && hit ? (
          <ChartTip
            x={hit.box.x + hit.box.w / 2}
            y={middle}
            plot={plot}
            title={hit.within ? `${hit.within}, ${hit.label}` : hit.label}
            rows={[
              { key: 'v', label: share(hit), value: exact(kind, hit.value), color: hit.color, swatch: 'bar' },
            ]}
          />
        ) : null}
        <span className="visually-hidden" aria-live="polite">
          {hit
            ? `${hit.within ? `${hit.within}, ` : ''}${hit.label}. ${exact(kind, hit.value)}, ${share(hit)}`
            : ''}
        </span>
      </div>
    </figure>
  )
}
