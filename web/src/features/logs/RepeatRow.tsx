import { useState } from 'react'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import { Badge, ChipList, Icon, RelativeTime, RouteLink, Tooltip } from '../../ui'
import { firstLine, formatCount, readable } from './derive'
import { levelTone, runOf } from './LogRow'
import type { Repeat } from './repeats'

const RUNS = 5

const CHIPS = 8

/** Lines that say the same thing as one row: how often, in which repositories and when last; it opens to the newest of them and the runs they came from. */
export const RepeatRow = ({ r }: { r: Repeat }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [open, setOpen] = useState(false)
  const { sample, lines, repos } = r
  const { head } = firstLine(readable(sample.text))
  const where = repos.length === 1 ? nameOf(repos[0] ?? '') : `${repos.length} repositories`
  const jobs = [...new Set(lines.map((l) => l.job))]
  const runs = [...new Map(lines.map((l) => [`${l.repo}/${l.run_id}/${l.job}`, l])).values()]
  return (
    <li className={open ? 'lg-row is-open' : 'lg-row'} data-level={sample.level}>
      <Tooltip title={head} description={repos.map(nameOf).join(', ')} disabled={open}>
        {(bind) => (
          <button
            type="button"
            {...bind}
            className="lg-head is-repeat"
            aria-expanded={open}
            onClick={() => setOpen((v) => !v)}
          >
            <Icon name={open ? 'chevron-down' : 'chevron-right'} size={12} />
            <span className="lg-times mono">{`${formatCount(lines.length)}×`}</span>
            <Badge tone={levelTone[sample.level]}>{sample.level}</Badge>
            <span className="lg-crumb mono muted">{where}</span>
            <span className="lg-text mono">
              <span className="lg-first truncate">{head}</span>
            </span>
            <span className="lg-last muted">
              <RelativeTime at={sample.t} now={now} />
            </span>
          </button>
        )}
      </Tooltip>
      {open ? (
        <div className="lg-detail">
          <pre className="lg-full mono">{sample.text}</pre>
          <ChipList values={[...repos.map(nameOf), ...jobs].slice(0, CHIPS)} />
          <ul className="lg-runs">
            {runs.slice(0, RUNS).map((l) => (
              <li key={`${l.repo}/${l.run_id}/${l.job}`}>
                <RouteLink className="row-link" to={runOf(l)}>
                  {`${nameOf(l.repo)}, ${l.job}`}
                </RouteLink>{' '}
                <span className="muted">
                  <RelativeTime at={l.t} now={now} />
                </span>
              </li>
            ))}
          </ul>
          {runs.length > RUNS ? (
            <p className="lg-count">{`and ${formatCount(runs.length - RUNS)} older jobs`}</p>
          ) : null}
        </div>
      ) : null}
    </li>
  )
}
