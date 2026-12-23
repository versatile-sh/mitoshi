import { useContext, useMemo } from 'react'
import { href, useScopeRepo } from '../../../app/route'
import { matchesRepo, useVariables } from '../../../app/variables'
import { useMedia } from '../../../lib/media'
import { shortRepo } from '../../../lib/repo'
import { sum } from '../../../lib/stats'
import { capped, Cell, ClipLink, ErrorState, Icon, OrgScope, Skeleton, useFirstLoad } from '../../../ui'
import { ClipText } from '../../fleet/ClipText'
import { useHalt } from '../../fleet/useHalt'
import { Age } from '../../overview/Age'
import { useOverview } from '../../overview/api'
import { MoreLine } from '../../overview/MoreLine'
import { mergeOpenPrs } from '../../prs/derive'
import { GatherPrs, type RepoPrs } from '../../prs/GatherPrs'
import { NoOpenPrs } from '../../prs/NoOpenPrs'
import type { PrSummary } from '../../prs/types'
import { busiestWithPrs, checksOf } from './openPrs'

const MOST_REPOS = 12
const MOST_ROWS = { room: 25, narrow: 6 }

const Row = ({ pr }: { pr: PrSummary }) => {
  const org = useContext(OrgScope)
  const checks = checksOf(pr.checks)
  return (
    <li>
      <Icon
        name="pr"
        className={pr.draft ? 'board-pr is-draft' : 'board-pr'}
        label={pr.draft ? 'Draft' : 'Open'}
      />
      <span className="hm-what">
        <ClipLink
          className="hm-name row-link"
          tip={pr.title}
          to={href({ name: 'pr', repo: pr.repo, number: pr.number })}
        >
          {pr.title}
        </ClipLink>
        <ClipText className="hm-where" tabbable={false}>
          {[shortRepo(pr.repo, org), `#${pr.number}`, pr.author].join(' · ')}
        </ClipText>
      </span>
      <span className="hm-state">
        <span className={`board-checks tone-${checks.tone}`}>{checks.text}</span>
        <Age at={pr.updated_at} />
      </span>
    </li>
  )
}

type RowsProps = { slices: readonly RepoPrs[]; open: number; to: string }

const Rows = ({ slices, open, to }: RowsProps) => {
  const all = mergeOpenPrs(slices.map((s) => s.prs))
  const room = useMedia('(min-width: 64rem)')
  const { rows } = capped(all, room ? MOST_ROWS.room : MOST_ROWS.narrow)
  const failed = slices.filter((s) => s.failed !== null)
  if (rows.length === 0 && slices.some((s) => s.pending)) return <Skeleton lines={5} />
  if (rows.length === 0 && failed.length > 0)
    return <ErrorState error={failed[0]?.failed} onRetry={() => failed.forEach((s) => s.retry())} />
  return (
    <>
      <ul className="hm-list" aria-label="Open pull requests">
        {rows.map((pr) => (
          <Row key={`${pr.repo}#${pr.number}`} pr={pr} />
        ))}
      </ul>
      <MoreLine hidden={Math.max(open, all.length) - rows.length} to={to} />
    </>
  )
}

/** The open pull requests with the state of their checks, the ones that changed last first. Of a large fleet it reads the repositories that ran last. */
export const OpenPrs = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const first = useFirstLoad(isLoading, data !== undefined)
  const repo = useScopeRepo()
  const vars = useVariables()
  const { gap } = useHalt()
  const cards = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const asked = useMemo(() => busiestWithPrs(cards, MOST_REPOS), [cards])
  const open = sum(cards.map((r) => r.open_prs))
  const to = href(repo ? { name: 'repo', repo, tab: 'prs' } : { name: 'prs' })
  return (
    <Cell
      id="open-prs"
      body="list"
      stale={isError && data !== undefined}
      title="Open pull requests"
      info="Open pull requests with the state of their checks, the ones that changed last first. A row opens its pull request."
      meta={first || open === 0 ? undefined : `${open} open`}
      seeAll={{ to, label: 'All pull requests' }}
    >
      {first ? (
        <Skeleton lines={5} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : asked.length === 0 ? (
        <NoOpenPrs gap={gap} />
      ) : (
        <GatherPrs repos={asked}>{(slices) => <Rows slices={slices} open={open} to={to} />}</GatherPrs>
      )}
    </Cell>
  )
}
