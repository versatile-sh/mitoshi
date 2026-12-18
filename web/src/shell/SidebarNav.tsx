import type { ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, repoOf, useRoute } from '../app/route'
import { togglePin } from '../app/uiSlice'
import type { RepoCardData } from '../features/overview/types'
import { relative } from '../lib/format'
import { useNow } from '../lib/now'
import { Avatar, Badge, Button, Icon, SideTip, StatusIcon } from '../ui'
import type { RunSummary } from '../model/types'
import { navCounts, recentRuns, type NavCount } from './counts'
import { navIdOf, navRoute, visibleSections, type NavItem } from './nav'

type Props = {
  expanded: boolean
  isAdmin: boolean
  repos: RepoCardData[]
  onNavigate: () => void
}

const Group = ({
  title,
  expanded,
  children,
}: {
  title: string | null
  expanded: boolean
  children: ReactNode
}) => (
  <section className="nav-group">
    {title ? expanded ? <h3 className="nav-title">{title}</h3> : <hr className="nav-rule" /> : null}
    <ul className="nav-list">{children}</ul>
  </section>
)

const NavLink = ({
  item,
  active,
  target,
  count,
  expanded,
  onNavigate,
}: {
  item: NavItem
  active: boolean
  target: string
  count: NavCount | undefined
  expanded: boolean
  onNavigate: () => void
}) => (
  <li>
    <SideTip title={item.label} description={item.description}>
      {(bind) => (
        <a
          {...bind}
          className={active ? 'nav-item is-active' : 'nav-item'}
          href={target}
          aria-current={active ? 'page' : undefined}
          aria-label={count ? `${item.label}, ${count.value} ${count.label}` : item.label}
          onClick={onNavigate}
        >
          <Icon name={item.icon} />
          <span className="nav-label">{expanded ? item.label : item.short}</span>
          {count ? (
            <span className="nav-count">
              <Badge tone={count.tone}>{count.value}</Badge>
            </span>
          ) : null}
        </a>
      )}
    </SideTip>
  </li>
)

const nameOf = (repo: string): string => repo.slice(repo.indexOf('/') + 1)

const PinnedRepo = ({
  repo,
  card,
  expanded,
  onNavigate,
}: {
  repo: string
  card: RepoCardData | undefined
  expanded: boolean
  onNavigate: () => void
}) => {
  const dispatch = useAppDispatch()
  const target = href({ name: 'runs', repo })
  return (
    <li className="nav-pin">
      <SideTip title={repo} description="Pipelines of this repository">
        {(bind) => (
          <a {...bind} className="nav-item" href={target} onClick={onNavigate} aria-label={repo}>
            {expanded ? (
              <>
                <span className={`health-dot is-${card?.health ?? 'unknown'}`} aria-hidden />
                <span className="nav-label">
                  <span className="dt-owner">{repo.slice(0, repo.indexOf('/') + 1)}</span>
                  {nameOf(repo)}
                </span>
              </>
            ) : (
              <>
                <Avatar name={nameOf(repo)} size="sm" />
                <span className="nav-label">{nameOf(repo)}</span>
              </>
            )}
          </a>
        )}
      </SideTip>
      {expanded ? (
        <Button
          variant="ghost"
          icon="star"
          className="pin-btn is-pinned"
          aria-label={`Unpin ${repo}`}
          onClick={() => dispatch(togglePin(repo))}
        />
      ) : null}
    </li>
  )
}

const RecentRun = ({ run, onNavigate }: { run: RunSummary; onNavigate: () => void }) => {
  const now = useNow()
  return (
    <li>
      <a
        className="nav-item nav-run"
        href={href({ name: 'run', repo: run.repo, id: run.id, attempt: run.attempt })}
        onClick={onNavigate}
        title={`${run.repo} · ${run.title || run.workflow}`}
      >
        <StatusIcon status={run.status} conclusion={run.conclusion} />
        <span className="nav-label">{run.title || run.workflow}</span>
        <span className="nav-when mono">{relative(run.created_at, now).replace(' ago', '')}</span>
      </a>
    </li>
  )
}

export const SidebarNav = ({ expanded, isAdmin, repos, onNavigate }: Props) => {
  const remembered = useAppSelector((s) => s.ui.repo)
  const pins = useAppSelector((s) => s.ui.pins)
  const route = useRoute(remembered)
  const repo = repoOf(route) || remembered
  const counts = navCounts(repos)
  const active = navIdOf(route)
  const cards = new Map(repos.map((r) => [r.repo, r]))
  const recent = recentRuns(repos, 4)

  return (
    <nav className="side-scroll" aria-label="Primary">
      {pins.length > 0 || expanded ? (
        <Group title="Pinned" expanded={expanded}>
          {pins.length === 0 ? (
            <li className="nav-hint">Pin a repository from the Repositories page.</li>
          ) : (
            pins.map((p) => (
              <PinnedRepo key={p} repo={p} card={cards.get(p)} expanded={expanded} onNavigate={onNavigate} />
            ))
          )}
        </Group>
      ) : null}
      {visibleSections(isAdmin).map((s) => (
        <Group key={s.id} title={s.title} expanded={expanded}>
          {s.items.map((item) => (
            <NavLink
              key={item.id}
              item={item}
              active={item.id === active}
              target={href(navRoute(item.id, repo))}
              count={counts[item.id]}
              expanded={expanded}
              onNavigate={onNavigate}
            />
          ))}
        </Group>
      ))}
      {expanded && recent.length > 0 ? (
        <Group title="Recent runs" expanded>
          {recent.map((r) => (
            <RecentRun key={`${r.repo}/${r.id}/${r.attempt}`} run={r} onNavigate={onNavigate} />
          ))}
        </Group>
      ) : null}
    </nav>
  )
}
