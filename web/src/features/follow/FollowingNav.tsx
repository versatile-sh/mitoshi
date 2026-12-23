import { memo } from 'react'
import { href } from '../../app/route'
import { runName } from '../../lib/runName'
import type { Conclusion } from '../../model/types'
import { Button, Icon, RouteLink, statusLook, Tooltip } from '../../ui'
import { useFollowsQuery, useUnfollowMutation } from './api'
import { donePart, endLine, followKey, followRows, isOver, placeLine } from './derive'
import type { Follow } from './types'
import './follow.css'

const RING = 2 * Math.PI * 6

const Progress = ({ follow }: { follow: Follow }) => (
  <svg
    className={follow.jobsFailed > 0 ? 'follow-ring is-failing' : 'follow-ring'}
    viewBox="0 0 16 16"
    aria-hidden
  >
    <circle cx="8" cy="8" r="6" />
    <circle cx="8" cy="8" r="6" strokeDasharray={`${donePart(follow) * RING} ${RING}`} />
  </svg>
)

const Ended = ({ conclusion }: { conclusion: Conclusion }) => {
  const { icon, tone } = statusLook('completed', conclusion)
  return (
    <span className={`status-icon tone-${tone}`} aria-hidden>
      {icon === 'spin' ? null : <Icon name={icon} />}
    </span>
  )
}

const stateOf = (f: Follow): string => {
  if (isOver(f)) return endLine(f)
  const { label } = statusLook(f.status)
  return f.jobsTotal > 0 ? `${label}, ${f.jobsDone} of ${f.jobsTotal} jobs done` : label
}

type RowProps = { follow: Follow; expanded: boolean; onNavigate: () => void }

const FollowRow = ({ follow, expanded, onNavigate }: RowProps) => {
  const [unfollow] = useUnfollowMutation()
  const name = runName({ ...follow, number: follow.number || undefined })
  const over = isOver(follow)
  return (
    <li className="nav-pin">
      <Tooltip
        title={name}
        description={`${stateOf(follow)}. ${follow.note || placeLine(follow)}`}
        placement="right"
      >
        {(bind) => (
          <RouteLink
            className="nav-item"
            to={href({ name: 'run', repo: follow.repo, id: follow.id, attempt: 0 })}
            onNavigate={onNavigate}
            {...bind}
          >
            <span className="nav-glyph">
              {over ? <Ended conclusion={follow.conclusion} /> : <Progress follow={follow} />}
            </span>
            <span className="nav-label">{name}</span>
            {over || follow.jobsTotal === 0 ? null : (
              <span className="follow-count" aria-hidden>
                {follow.jobsDone}/{follow.jobsTotal}
              </span>
            )}
            <span className="visually-hidden">{stateOf(follow)}</span>
          </RouteLink>
        )}
      </Tooltip>
      <Button
        variant="ghost"
        icon="x"
        className="pin-btn"
        aria-label={over ? `Remove ${name} from the menu` : `Stop following ${name}`}
        inert={!expanded}
        onClick={() => void unfollow({ repo: follow.repo, id: follow.id })}
      />
    </li>
  )
}

/** The runs this person follows, in the menu: how far each one is, and how it ended until it is removed. */
export const FollowingNav = memo(
  ({ expanded, onNavigate }: { expanded: boolean; onNavigate: () => void }) => {
    const { data } = useFollowsQuery()
    const rows = followRows(data)
    if (rows.length === 0) return null
    return (
      <section className="nav-group">
        <h3 className="nav-heading">
          <span className="nav-title">Following</span>
        </h3>
        <ul className="nav-list">
          {rows.map((f) => (
            <FollowRow key={followKey(f)} follow={f} expanded={expanded} onNavigate={onNavigate} />
          ))}
        </ul>
      </section>
    )
  },
)
