import { useContext, useMemo } from 'react'
import { useRowsAhead, type RowAim } from '../../../api/ahead'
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
import { useOpenPrsQuery } from '../../prs/api'
import { prKey } from '../../prs/derive'
import { NoOpenPrs } from '../../prs/NoOpenPrs'
import { prFirst } from '../../prs/tabsAhead'
import type { PrSummary } from '../../prs/types'
import { busiestWithPrs, checksOf } from './openPrs'

const MOST_REPOS = 12
const MOST_ROWS = { room: 25, narrow: 6 }

const Row = ({ pr, aim }: { pr: PrSummary; aim: RowAim<PrSummary> }) => {
  const org = useContext(OrgScope)
  const checks = checksOf(pr.checks)
  return (
    <li onPointerMove={(e) => aim(e.pointerType === 'touch' ? null : pr)} onClick={() => aim(pr, true)}>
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

type RowsProps = { prs: readonly PrSummary[]; open: number; to: string }

const Rows = ({ prs, open, to }: RowsProps) => {
  const room = useMedia('(min-width: 64rem)')
  const aim = useRowsAhead(prKey, prFirst)
  const { rows } = capped(prs, room ? MOST_ROWS.room : MOST_ROWS.narrow)
  return (
    <>
      <ul className="hm-list" aria-label="Open pull requests" onPointerLeave={() => aim(null)}>
        {rows.map((pr) => (
          <Row key={prKey(pr)} pr={pr} aim={aim} />
        ))}
      </ul>
      <MoreLine hidden={Math.max(open, prs.length) - rows.length} to={to} />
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
  const repos = useMemo(() => busiestWithPrs(cards, MOST_REPOS).toSorted(), [cards])
  const prs = useOpenPrsQuery({ repos }, { skip: repos.length === 0 })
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
      ) : repos.length === 0 ? (
        <NoOpenPrs gap={gap} />
      ) : prs.data ? (
        <Rows prs={prs.data.prs} open={open} to={to} />
      ) : prs.isError ? (
        <ErrorState error={prs.error} onRetry={() => void prs.refetch()} />
      ) : (
        <Skeleton lines={5} />
      )}
    </Cell>
  )
}
