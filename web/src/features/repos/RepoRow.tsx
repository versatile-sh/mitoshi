import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { selectFavourite, toggleFavourite } from '../../app/workspaceSlice'
import { duration, pct, relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge, Delta, Icon, RepoName, RouteLink, Sparkline, StatusIcon } from '../../ui'
import { healthText } from '../overview/RepoCard'
import { sparkLabel, sparkTone } from '../overview/derive'
import type { RepoCardData } from '../overview/types'
import { rateTone } from '../fleet/derive'
import { RepoMark } from '../fleet/RepoMark'

const healthTone = { ok: 'ok', warn: 'warn', failing: 'danger', unknown: 'neutral' } as const

const FavouriteToggle = ({ repo }: { repo: string }) => {
  const dispatch = useAppDispatch()
  const favourite = useAppSelector((s) => selectFavourite(s, repo))
  return (
    <button
      type="button"
      className={favourite ? 'rp-pin is-pinned' : 'rp-pin'}
      aria-pressed={favourite}
      aria-label={`Favourite ${repo}`}
      title={favourite ? 'Remove from favourites' : 'Add to favourites'}
      onClick={() => dispatch(toggleFavourite(repo))}
    >
      <Icon name="star" size={16} />
    </button>
  )
}

const activity = (card: RepoCardData): string => {
  const parts = [
    card.running > 0 ? `${card.running} running` : '',
    card.queued > 0 ? `${card.queued} queued` : '',
  ].filter(Boolean)
  return parts.length > 0 ? parts.join(' · ') : 'idle'
}

export const RepoRow = ({ card }: { card: RepoCardData }) => {
  const now = useNow(60_000)
  const last = card.last_run
  const failed = card.sparkline.filter(
    (p) => p.conclusion === 'failure' || p.conclusion === 'timed_out',
  ).length
  return (
    <tr>
      <td className="col-main">
        <span className="dt-name rp-name">
          <FavouriteToggle repo={card.repo} />
          <RepoMark repo={card.repo} size="sm" />
          <RouteLink
            className="rp-repo"
            to={href({ name: 'repo', repo: card.repo, tab: 'overview' })}
            title={card.repo}
          >
            <RepoName repo={card.repo} />
          </RouteLink>
          <Badge tone={healthTone[card.health]}>{healthText[card.health].label}</Badge>
        </span>
      </td>
      <td>
        <span className="rp-runs">
          <span className="mono rp-active">{activity(card)}</span>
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
      <td className="col-num col-figure mono">
        <Delta pct={card.p50_trend_pct} />
        <span>{duration(card.p50_duration_s)}</span>
      </td>
      <td className="col-num mono">
        <RouteLink
          to={href({ name: 'repo', repo: card.repo, tab: 'prs' })}
          aria-label={`${card.open_prs} open pull requests of ${card.repo}`}
        >
          {card.open_prs}
        </RouteLink>
      </td>
      <td className="col-last">
        {last ? (
          <span className="rp-last">
            <StatusIcon status={last.status} conclusion={last.conclusion} />
            <RouteLink
              className="rp-last-title"
              to={href({ name: 'run', repo: last.repo, id: last.id, attempt: last.attempt })}
              title={last.title || last.workflow}
            >
              {last.title || last.workflow}
            </RouteLink>
            <span className="muted mono rp-when">{relative(last.created_at, now)}</span>
          </span>
        ) : (
          <span className="muted">No runs yet</span>
        )}
      </td>
    </tr>
  )
}
