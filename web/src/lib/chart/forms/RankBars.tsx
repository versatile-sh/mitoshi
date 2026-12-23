import { useMemo, useRef } from 'react'
import { ClipLink } from '../../../ui/ClipLink'
import { Icon } from '../../../ui/Icon'
import { Tooltip } from '../../../ui/Tooltip'
import { useFlip } from '../../../ui/useFlip'
import { useChartSource } from '../source'
import { seenShare, useGrow } from './bar'
import { exact, measured } from './exact'
import { rankSource } from './sources'
import type { RankBarsProps, RankRow } from './types'
import { Vacant } from './Vacant'
import './forms.css'

/** The most rows drawn; the rest is counted under them. */
export const RANK_MAX = 100

type RowProps = { row: RankRow; peak: number } & Pick<RankBarsProps, 'kind' | 'picked' | 'onPick'>

const Row = ({ row, peak, kind, picked, onPick }: RowProps) => {
  const share = peak > 0 && measured(row.value) ? Math.min(1, Math.max(0, row.value / peak)) : 0
  const bar = useGrow()
  return (
    <>
      {row.to ? (
        <ClipLink to={row.to} tip={row.label} className="row-link ch-rank-name">
          {row.label}
        </ClipLink>
      ) : onPick ? (
        <Tooltip title={row.label} whenCut>
          {(bind) => (
            <button
              {...bind}
              type="button"
              className="row-link ch-rank-name"
              aria-pressed={picked?.includes(row.id) ?? false}
              onClick={() => onPick(row.id)}
            >
              <span className="ch-rank-tick" aria-hidden>
                {picked?.includes(row.id) ? <Icon name="check" size={12} /> : null}
              </span>
              <span className="clip">{row.label}</span>
            </button>
          )}
        </Tooltip>
      ) : (
        <Tooltip title={row.label} whenCut>
          {(bind) => (
            <span {...bind} className="clip ch-rank-name">
              {row.label}
            </span>
          )}
        </Tooltip>
      )}
      <span className="ch-rank-track" aria-hidden>
        <span
          ref={bar}
          className="ch-rank-bar"
          style={{ ['--v' as string]: seenShare(share), ['--c' as string]: row.color ?? 'var(--accent)' }}
        />
      </span>
      <span className="ch-rank-value mono">{measured(row.value) ? exact(kind, row.value) : '–'}</span>
      {row.note ? <span className="ch-rank-note">{row.note}</span> : null}
    </>
  )
}

/** Named things in the order of one number, each with its bar and its value: one line per row with the full name in a tooltip, a link or a tick box, and rows that glide when the order changes. */
export const RankBars = ({ label, kind, rows, picked, onPick }: RankBarsProps) => {
  const list = useRef<HTMLOListElement>(null)
  const figure = useChartSource(() => rankSource({ label, kind, rows }))
  const drawn = useMemo(() => rows.slice(0, RANK_MAX), [rows])
  const peak = Math.max(0, ...drawn.map((r) => (measured(r.value) ? r.value : 0)))
  useFlip(
    list,
    drawn.map((r) => r.id),
  )
  return (
    <figure className="ch ch-rank" ref={figure}>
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
      <Vacant when={rows.length === 0}>Nothing to rank in this range</Vacant>
      {rows.length > drawn.length ? (
        <p className="ch-more">{`${rows.length - drawn.length} more not drawn`}</p>
      ) : null}
    </figure>
  )
}
