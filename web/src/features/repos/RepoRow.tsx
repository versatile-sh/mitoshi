import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { togglePin } from '../../app/uiSlice'
import { duration, pct, relative, signedPct } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge, Icon, Sparkline, StatusIcon } from '../../ui'
import { HealthDot } from '../overview/RepoCard'
import { sparkLabel, sparkTone } from '../overview/derive'
import type { Health, RepoCardData } from '../overview/types'
import { rateTone } from './derive'

const healthLabel: Record<Health, string> = {
  ok: 'Healthy',
  warn: 'Needs attention',
  failing: 'Failing',
  unknown: 'Not enough data',
}

const healthTone = { ok: 'ok', warn: 'warn', failing: 'danger', unknown: 'neutral' } as const

const P50Trend = ({ value }: { value: number | null }) => {
  if (value === null || Math.abs(value) < 2) return null
  const worse = value > 0
  return (
    <span className={worse ? 'rp-trend is-bad' : 'rp-trend is-ok'}>
      <Icon name={worse ? 'arrow-up' : 'arrow-down'} size={12} />
      {signedPct(value)}
    </span>
  )
}

const PinToggle = ({ repo }: { repo: string }) => {
  const dispatch = useAppDispatch()
  const pinned = useAppSelector((s) => s.ui.pins.includes(repo))
  return (
    <button
      type="button"
      className={pinned ? 'rp-pin is-pinned' : 'rp-pin'}
      aria-pressed={pinned}
      aria-label={`Pin ${repo}`}
      title={pinned ? 'Unpin from the sidebar' : 'Pin to the sidebar'}
      onClick={() => dispatch(togglePin(repo))}
    >
      <Icon name="star" size={16} />
    </button>
  )
}

export const RepoRow = ({ card }: { card: RepoCardData }) => {
  const now = useNow()
  const [owner, name] = card.repo.split('/')
  const last = card.last_run
  const failed = card.sparkline.filter(
    (p) => p.conclusion === 'failure' || p.conclusion === 'timed_out',
  ).length
  return (
    <tr>
      <td className="rp-pin-cell">
        <PinToggle repo={card.repo} />
      </td>
      <td>
        <span className="dt-name">
          <HealthDot health={card.health} />
          <a
            className="rp-repo"
            href={href({ name: 'repo', repo: card.repo, tab: 'overview' })}
            title={card.repo}
          >
            {name ? <span className="dt-owner">{owner}/</span> : null}
            {name ?? card.repo}
          </a>
          <Badge tone="neutral" title="Default branch">
            {card.default_branch}
          </Badge>
        </span>
      </td>
      <td>
        <Badge tone={healthTone[card.health]}>{healthLabel[card.health]}</Badge>
      </td>
      <td>
        <span className="rp-runs">
          <span className="mono rp-active">
            {card.running} running · {card.queued} queued
          </span>
          {card.sparkline.length > 0 ? (
            <span className="rp-spark">
              <Sparkline
                label={`Last ${card.sparkline.length} runs, ${failed} failed`}
                points={card.sparkline.map((p) => ({
                  value: p.duration_s,
                  tone: sparkTone(p.conclusion),
                  label: sparkLabel(p),
                }))}
              />
            </span>
          ) : null}
        </span>
      </td>
      <td className={`col-num mono ${rateTone(card.success_rate_7d)}`}>{pct(card.success_rate_7d)}</td>
      <td className="col-num mono">
        {duration(card.p50_duration_s)} <P50Trend value={card.p50_trend_pct} />
      </td>
      <td className="col-num mono">
        <a
          href={href({ name: 'repo', repo: card.repo, tab: 'prs' })}
          aria-label={`${card.open_prs} open pull requests of ${card.repo}`}
        >
          {card.open_prs}
        </a>
      </td>
      <td>
        {last ? (
          <span className="rp-last">
            <StatusIcon status={last.status} conclusion={last.conclusion} />
            <a
              className="rp-last-title"
              href={href({ name: 'run', repo: last.repo, id: last.id, attempt: last.attempt })}
              title={last.title || last.workflow}
            >
              {last.title || last.workflow}
            </a>
            <span className="muted mono rp-when">{relative(last.created_at, now)}</span>
          </span>
        ) : (
          <span className="muted">No runs yet</span>
        )}
      </td>
    </tr>
  )
}
