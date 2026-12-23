import { memo } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { selectFavourite, toggleFavourite } from '../../app/workspaceSlice'
import { duration, pct, plural, signedPct } from '../../lib/format'
import { runName } from '../../lib/runName'
import type { RunSummary } from '../../model/types'
import {
  ClipLink,
  Icon,
  RelativeTime,
  RepoName,
  RouteLink,
  StatusIcon,
  Td,
  Tooltip,
  Trendline,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { rateTone } from '../fleet/derive'
import type { RepoCardData } from '../overview/types'
import { changeText, judgedOn, reasonText } from './fleetRepos'
import { changeOf, isSlower, type HistoryWindow } from './history'
import { healthText, noRuns } from './RepoHealth'
import { RunBars } from './RunBars'

const TOLD_PCT = 5

const FavouriteToggle = ({ repo }: { repo: string }) => {
  const dispatch = useAppDispatch()
  const favourite = useAppSelector((s) => selectFavourite(s, repo))
  return (
    <Tooltip title={favourite ? 'Remove from favourites' : 'Add to favourites'}>
      {(bind) => (
        <button
          type="button"
          {...bind}
          className={favourite ? 'rl-pin is-pinned' : 'rl-pin'}
          aria-pressed={favourite}
          aria-label={`Favourite ${repo}`}
          onClick={() => dispatch(toggleFavourite(repo))}
        >
          <Icon name="star" size={16} />
        </button>
      )}
    </Tooltip>
  )
}

const activityOf = (card: RepoCardData): string =>
  [card.running > 0 ? `${card.running} running` : '', card.queued > 0 ? `${card.queued} queued` : '']
    .filter(Boolean)
    .join(', ')

const Health = ({ card, now }: { card: RepoCardData; now: number }) => (
  <span className={`rl-health is-${card.health}`}>
    <span className={`health-dot is-${card.health}`} aria-hidden />
    <span className="rl-verdict">{healthText[card.health].label}</span>
    <ClipText className="rl-under" tip={`${reasonText(card, now)}. ${judgedOn(card)}`}>
      {reasonText(card, now)}
    </ClipText>
  </span>
)

const Duration = ({ card }: { card: RepoCardData }) => {
  const main = card.history?.main
  const change = changeOf(card.history)
  if (!main) return <span className="muted">–</span>
  const tip = [
    `Median of ${plural(main.runs, 'run')} of ${main.workflow}`,
    changeText(card) ? `newer half ${changeText(card)}` : '',
  ]
    .filter(Boolean)
    .join(', ')
  return (
    <span className="rl-two">
      <span className="mono">{duration(main.p50_s)}</span>
      <ClipText className={isSlower(card.history) ? 'rl-under is-slower' : 'rl-under'} tip={tip}>
        {[main.workflow, change && Math.abs(change.pct) >= TOLD_PCT ? signedPct(change.pct) : '']
          .filter(Boolean)
          .join(' ')}
      </ClipText>
    </span>
  )
}

const LastRun = ({ card, now }: { card: RepoCardData; now: number }) => {
  const last: RunSummary | undefined = card.last_run
  if (!last) return <span className="muted">{noRuns(card)}</span>
  const title = runName(last)
  return (
    <span className="rl-last">
      <StatusIcon status={last.status} conclusion={last.conclusion} />
      <ClipLink className="rl-title" to={runLink(last)} tip={title}>
        {title}
      </ClipLink>
      <span className="rl-under">
        <RelativeTime at={last.created_at} now={now} /> · {last.workflow}
      </span>
    </span>
  )
}

export type RepoRowProps = { card: RepoCardData; window: HistoryWindow | undefined; per: string; now: number }

/** One followed repository: what state it is in and why, what its runs did slot by slot, how long its main workflow takes and what ran last. */
export const RepoRow = memo(function RepoRow({ card, window, per, now }: RepoRowProps) {
  const { history } = card
  const activity = activityOf(card)
  return (
    <tr>
      <Td className="col-main">
        <span className="rl-name">
          <FavouriteToggle repo={card.repo} />
          <ClipLink
            className="rl-repo row-link"
            tip={card.repo}
            to={href({ name: 'repo', repo: card.repo, tab: 'overview' })}
          >
            <RepoName repo={card.repo} />
          </ClipLink>
          <span className="rl-under">
            {card.unread ? null : (
              <RouteLink className="rl-prs" to={href({ name: 'repo', repo: card.repo, tab: 'prs' })}>
                {card.open_prs > 0 ? plural(card.open_prs, 'open PR') : 'No open PR'}
              </RouteLink>
            )}
          </span>
        </span>
      </Td>
      <Td label="Health" className="rl-col-health">
        <Health card={card} now={now} />
      </Td>
      <Td label="Runs" className="col-num">
        <span className="mono">{card.unread ? '–' : (card.runs ?? card.sparkline.length)}</span>
      </Td>
      <Td label={per} className="rl-col-bars">
        <span className="rl-runs">
          {history && window ? <RunBars history={history} window={window} /> : <span className="rl-bars" />}
          <span className="rl-under">{activity}</span>
        </span>
      </Td>
      <Td label="Success" className="col-num">
        <span className={`mono ${rateTone(card.success_rate_7d)}`}>{pct(card.success_rate_7d)}</span>
      </Td>
      <Td label="Duration" className="col-num">
        <Duration card={card} />
      </Td>
      <Td label="Trend" className="rl-opt-trend">
        <span className="rl-trend">
          {history ? (
            <Trendline
              values={history.p50_s}
              tone={isSlower(history) ? 'warn' : 'neutral'}
              label={`Median duration of ${history.main.workflow}${changeText(card) ? `, newer half ${changeText(card)}` : ''}`}
            />
          ) : null}
        </span>
      </Td>
      <Td label="Last run" className="rl-col-last">
        <LastRun card={card} now={now} />
      </Td>
    </tr>
  )
})
