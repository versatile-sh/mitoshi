import { useLayoutEffect, useMemo, useRef } from 'react'
import { RouteLink } from '../../../ui/RouteLink'
import { useFlip } from '../../../ui/useFlip'
import { EASE, MOTION, prefersReducedMotion } from '../../motion'
import { exact, measured } from './exact'
import type { RankBarsProps, RankRow } from './types'
import './forms.css'

/** The most rows drawn; the rest is counted under them. */
export const RANK_MAX = 100

const useGrow = () => {
  const bar = useRef<HTMLSpanElement>(null)
  useLayoutEffect(function growOnce() {
    if (prefersReducedMotion()) return
    bar.current?.animate?.([{ transform: 'translateX(-100%)' }, {}], {
      duration: MOTION.morph,
      easing: EASE.settle,
    })
  }, [])
  return bar
}

type RowProps = { row: RankRow; peak: number } & Pick<RankBarsProps, 'kind' | 'picked' | 'onPick'>

const Row = ({ row, peak, kind, picked, onPick }: RowProps) => {
  const share = peak > 0 && measured(row.value) ? Math.min(1, Math.max(0, row.value / peak)) : 0
  const bar = useGrow()
  return (
    <>
      {row.to ? (
        <RouteLink to={row.to} className="row-link ch-rank-name">
          {row.label}
        </RouteLink>
      ) : onPick ? (
        <button
          type="button"
          className="row-link ch-rank-name"
          aria-pressed={picked?.includes(row.id) ?? false}
          onClick={() => onPick(row.id)}
        >
          {row.label}
        </button>
      ) : (
        <span className="ch-rank-name">{row.label}</span>
      )}
      <span className="ch-rank-track" aria-hidden>
        <span
          ref={bar}
          className="ch-rank-bar"
          style={{ ['--v' as string]: share, ['--c' as string]: row.color ?? 'var(--accent)' }}
        />
      </span>
      <span className="ch-rank-value mono">{measured(row.value) ? exact(kind, row.value) : '–'}</span>
      {row.note ? <span className="ch-rank-note">{row.note}</span> : null}
    </>
  )
}

/** Named things in the order of one number, each with its bar and its value: whole names, a link or a button per row, and rows that glide when the order changes. */
export const RankBars = ({ label, kind, rows, picked, onPick }: RankBarsProps) => {
  const list = useRef<HTMLOListElement>(null)
  const drawn = useMemo(() => rows.slice(0, RANK_MAX), [rows])
  const peak = Math.max(0, ...drawn.map((r) => (measured(r.value) ? r.value : 0)))
  useFlip(
    list,
    drawn.map((r) => r.id),
  )
  return (
    <figure className="ch ch-rank">
      <ol
        ref={list}
        aria-label={label}
        className={[drawn.some((r) => r.note) ? 'has-notes' : '', picked?.length ? 'has-picks' : '']
          .filter(Boolean)
          .join(' ')}
      >
        {drawn.map((r) => (
          <li key={r.id}>
            <Row row={r} peak={peak} kind={kind} picked={picked} onPick={onPick} />
          </li>
        ))}
      </ol>
      {rows.length > drawn.length ? (
        <p className="ch-more">{`${rows.length - drawn.length} more not drawn`}</p>
      ) : null}
    </figure>
  )
}
