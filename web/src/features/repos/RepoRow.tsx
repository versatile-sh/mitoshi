import { memo, type ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { selectFavourite, toggleFavourite } from '../../app/workspaceSlice'
import { duration, plural, signedPct } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import { runName, runWorkflowLine } from '../../lib/runName'
import { workflowOf } from '../../lib/workflow'
import type { RunSummary } from '../../model/types'
import { ClipLink, Icon, Moment, RepoName, RouteLink, StatusIcon, Td, Tooltip } from '../../ui'
import type { RepoCardData } from '../overview/types'
import { changeText, COUNTED, countedRuns, judgedOn, passedShare, type Reason } from './fleetRepos'
import { changeOf, isSlower, type HistoryWindow } from './history'
import { nameParts } from './longName'
import { MedianLine } from './MedianLine'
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

const Name = ({ repo }: { repo: string }) => {
  const [, end] = nameParts(nameOf(repo))
  return (
    <ClipLink
      className={end ? 'rl-repo is-long row-link' : 'rl-repo row-link'}
      tip={repo}
      to={href({ name: 'repo', repo, tab: 'overview' })}
      {...(end ? { 'aria-label': nameOf(repo) } : {})}
    >
      {end ? (
        <>
          <span className="clip">
            <RepoName repo={repo.slice(0, -end.length)} />
          </span>
          <span>{end}</span>
        </>
      ) : (
        <RepoName repo={repo} />
      )}
    </ClipLink>
  )
}

const activityOf = (card: RepoCardData): string =>
  [card.running > 0 ? `${card.running} running` : '', card.queued > 0 ? `${card.queued} queued` : '']
    .filter(Boolean)
    .join(', ')

type UnderProps = { tip: string; why?: string; className: string; focus?: boolean; children: ReactNode }

const Under = ({ tip, why, className, focus = false, children }: UnderProps) => (
  <Tooltip title={tip} description={why} placement="below">
    {(bind) => (
      <span {...bind} {...(focus ? { tabIndex: 0 } : {})} className={`rl-under ${className}`}>
        {children}
      </span>
    )}
  </Tooltip>
)

const Health = ({ card, who, what, where, more }: Reason & { card: RepoCardData }) => (
  <span className={`rl-health is-${card.health}`}>
    <span className={`health-dot is-${card.health}`} aria-hidden />
    <span className="rl-verdict">{healthText[card.health].label}</span>
    <Under tip={`${who} ${what}${where}${more}`.trim()} why={judgedOn(card)} className="rl-reason">
      {who ? <span className="clip">{who}</span> : null}
      <span className="rl-what">{what}</span>
      {where ? <span>{where}</span> : null}
      {more ? <span>{more}</span> : null}
    </Under>
  </span>
)

const Unit = ({ children }: { children: string }) => <span className="rl-unit">{children}</span>

const Runs = ({ card }: { card: RepoCardData }) => {
  const { runs, ofAll, unit, tip } = countedRuns(card)
  return (
    <>
      <span className="rl-two">
        <span className="mono">{runs}</span>
        {ofAll ? (
          <Under tip={tip} why={COUNTED} className="clip">
            {ofAll}
          </Under>
        ) : null}
      </span>
      <Unit>{unit}</Unit>
    </>
  )
}

const Passed = ({ card }: { card: RepoCardData }) => {
  const { text, tone } = passedShare(card)
  return <span className={`mono ${tone}`.trim()}>{text}</span>
}

const figure = (name: string, known: boolean): string => `col-num rl-col-${name}${known ? '' : ' is-none'}`

const Duration = ({ card }: { card: RepoCardData }) => {
  const main = card.history?.main
  const change = changeOf(card.history)
  if (!main) return <span className="muted">–</span>
  const tip = [
    `Usual time of ${plural(main.runs, 'run')} of ${main.workflow}`,
    changeText(card) ? `newer half ${changeText(card)}` : '',
  ]
    .filter(Boolean)
    .join(', ')
  return (
    <span className="rl-two">
      <span className="mono">{duration(main.p50_s)}</span>
      <Under tip={tip} className={isSlower(card.history) ? 'clip is-slower' : 'clip'} focus>
        {[
          main.workflow,
          change && Math.abs(change.pct) >= TOLD_PCT ? signedPct(Math.max(-99, change.pct)) : '',
        ]
          .filter(Boolean)
          .join(' ')}
      </Under>
    </span>
  )
}

const LastRun = ({ card, started }: Pick<RepoRowProps, 'card' | 'started'>) => {
  const last: RunSummary | undefined = card.last_run
  if (!last) return <span className="muted">{noRuns(card)}</span>
  const title = runName(last)
  return (
    <span className="rl-last">
      <StatusIcon status={last.status} conclusion={last.conclusion} />
      <ClipLink className="rl-title goes" to={runLink(last)} tip={title}>
        {title}
      </ClipLink>
      <span className="rl-under">
        <Moment at={last.created_at}>{started}</Moment>
        {runWorkflowLine(last) ? ` · ${workflowOf(last.workflow)}` : ''}
        {last.branch ? <span className="rl-branch"> · {last.branch}</span> : null}
      </span>
    </span>
  )
}

export type RepoRowProps = Reason & {
  card: RepoCardData
  window: HistoryWindow | undefined
  per: string
  started: string
}

/** One followed repository: what state it is in and why, what its runs did slot by slot, how long its main workflow takes and what ran last. What depends on the clock comes in as words, so a minute draws only the rows it changes. */
export const RepoRow = memo(function RepoRow(p: RepoRowProps) {
  const { card, window, per, who, what, where, more, started } = p
  const { history } = card
  const activity = activityOf(card)
  return (
    <tr>
      <Td className="col-main">
        <span className="rl-name">
          <FavouriteToggle repo={card.repo} />
          <Name repo={card.repo} />
          <span className="rl-under">
            {card.unread ? null : card.open_prs > 0 ? (
              <RouteLink className="goes" to={href({ name: 'repo', repo: card.repo, tab: 'prs' })}>
                {plural(card.open_prs, 'open PR')}
              </RouteLink>
            ) : (
              'No open PR'
            )}
          </span>
        </span>
      </Td>
      <Td label="Health" className="rl-col-health">
        <Health card={card} who={who} what={what} where={where} more={more} />
      </Td>
      <Td label="Runs" className={figure('runs', !card.unread)}>
        <Runs card={card} />
      </Td>
      <Td label={per} className="rl-col-bars">
        <span className="rl-runs">
          {history && window ? <RunBars history={history} window={window} /> : <span className="rl-bars" />}
          <span className="rl-under">{activity}</span>
        </span>
      </Td>
      <Td label="Success" className={figure('passed', history !== undefined)}>
        <Passed card={card} />
        <Unit>passed</Unit>
      </Td>
      <Td label="Duration" className={figure('time', history !== undefined)}>
        <Duration card={card} />
      </Td>
      <Td label="Trend" className="rl-opt-trend">
        {history && window ? (
          <MedianLine history={history} window={window} change={changeText(card)} />
        ) : null}
      </Td>
      <Td label="Last run" className="rl-col-last">
        <LastRun card={card} started={started} />
      </Td>
    </tr>
  )
})
