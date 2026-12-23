import type { KeyboardEvent } from 'react'
import { Button, SearchField } from '../../ui'
import { formatCount } from '../logs/derive'

export type LogBarProps = {
  query: string
  onQuery: (query: string) => void
  hits: number
  hit: number
  onHit: (dir: 1 | -1) => void
  failures: number
  failure: number
  onFailure: () => void
  copied: boolean
  follow?: { on: boolean; toggle: () => void } | undefined
  wrap?: { on: boolean; toggle: () => void } | undefined
  all?: { open: boolean; toggle: () => void } | undefined
}

const found = (query: string, hits: number, hit: number): string => {
  if (query.trim().length < 2) return ''
  if (hits === 0) return 'No matches'
  return hit > 0 ? `${formatCount(hit)} of ${formatCount(hits)}` : formatCount(hits)
}

/** The one line of tools over a log: find, the next failure, and how the lines are shown. */
export const LogBar = ({
  query,
  onQuery,
  hits,
  hit,
  onHit,
  failures,
  failure,
  onFailure,
  copied,
  follow,
  wrap,
  all,
}: LogBarProps) => {
  const onKey = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key === 'Enter' && e.target instanceof HTMLInputElement) {
      e.preventDefault()
      onHit(e.shiftKey ? -1 : 1)
    } else if (e.key === 'Escape' && query !== '') {
      e.preventDefault()
      e.stopPropagation()
      onQuery('')
    }
  }
  return (
    <div className="log-bar" role="toolbar" aria-label="Log tools">
      <div className="log-find" role="search" onKeyDown={onKey}>
        <SearchField
          label="Find in this log"
          placeholder="Find in this log"
          value={query}
          onChange={onQuery}
          trailing={
            <span className="log-find-count" role="status">
              {copied ? 'Link copied' : found(query, hits, hit)}
            </span>
          }
        />
        <Button
          variant="ghost"
          icon="arrow-up"
          aria-label="Previous match"
          disabled={hits === 0}
          onClick={() => onHit(-1)}
        />
        <Button
          variant="ghost"
          icon="arrow-down"
          aria-label="Next match"
          disabled={hits === 0}
          onClick={() => onHit(1)}
        />
      </div>
      {failures > 0 ? (
        <Button variant="ghost" icon="x-circle" className="log-bar-fail" onClick={onFailure}>
          {failures === 1 ? 'Show failure' : 'Next failure'}
          {failures > 1 ? <span className="log-bar-at mono">{`${failure || 1}/${failures}`}</span> : null}
        </Button>
      ) : null}
      {follow ? (
        <Button
          variant="ghost"
          className={follow.on ? 'is-on' : ''}
          aria-pressed={follow.on}
          icon="arrow-down"
          onClick={follow.toggle}
        >
          Follow
        </Button>
      ) : null}
      {wrap ? (
        <Button variant="ghost" className="log-bar-view" onClick={wrap.toggle}>
          {wrap.on ? 'Unwrap lines' : 'Wrap lines'}
        </Button>
      ) : null}
      {all ? (
        <Button variant="ghost" className="log-bar-view" onClick={all.toggle}>
          {all.open ? 'Collapse all' : 'Expand all'}
        </Button>
      ) : null}
    </div>
  )
}
