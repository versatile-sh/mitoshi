import type { ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, repoOf, useRoute } from '../app/route'
import { togglePin } from '../app/uiSlice'
import type { RepoCardData } from '../features/overview/types'
import { relative } from '../lib/format'
import { useNow } from '../lib/now'
import { Badge, Button, Icon, Popover, SideTip, StatusIcon, type IconName } from '../ui'
import type { RunSummary } from '../model/types'
import { navCounts, recentRuns, type NavCount } from './counts'
import { navIdOf, navRoute, sectionOf, visibleSections, type NavItem, type NavSection } from './nav'
import { isSectionOpen, setSectionOpen, useSectionChoices } from './sections'

const RECENT_RUNS = 3

type Props = {
  expanded: boolean
  isAdmin: boolean
  repos: RepoCardData[]
  onNavigate: () => void
}

type SectionProps = {
  id: string
  title: string | null
  icon: IconName
  open: boolean
  locked: boolean
  expanded: boolean
  flyout: (close: () => void) => ReactNode
  children: ReactNode
}

const Section = ({ id, title, icon, open, locked, expanded, flyout, children }: SectionProps) => {
  const bodyId = `nav-${id}`
  if (!title) {
    return (
      <section className="nav-group">
        <ul className="nav-list">{children}</ul>
      </section>
    )
  }
  if (!expanded) {
    return (
      <section className="nav-group">
        <hr className="nav-rule" />
        {locked ? (
          <ul className="nav-list">{children}</ul>
        ) : (
          <Popover
            label={title}
            tip={title}
            placement="right"
            caret={false}
            triggerClassName="nav-item nav-group-btn"
            trigger={<Icon name={icon} />}
          >
            {flyout}
          </Popover>
        )}
      </section>
    )
  }
  return (
    <section className="nav-group">
      <h3 className="nav-heading">
        <button
          type="button"
          className="nav-title"
          aria-expanded={open}
          aria-controls={bodyId}
          disabled={locked}
          onClick={() => setSectionOpen(id, !open)}
        >
          <Icon name="chevron-down" size={12} />
          <span>{title}</span>
        </button>
      </h3>
      {open ? (
        <ul className="nav-list" id={bodyId}>
          {children}
        </ul>
      ) : null}
    </section>
  )
}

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
    <SideTip title={item.label} description={item.description} disabled={expanded}>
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
          {expanded ? <span className="nav-label">{item.label}</span> : null}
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

const FlyoutLinks = ({
  section,
  route,
  active,
  onNavigate,
  close,
}: {
  section: NavSection
  route: (item: NavItem) => string
  active: string
  onNavigate: () => void
  close: () => void
}) => (
  <div className="flyout" role="menu" aria-label={section.title ?? undefined}>
    {section.items.map((item) => (
      <a
        key={item.id}
        role="menuitem"
        className={item.id === active ? 'menu-item is-active' : 'menu-item'}
        href={route(item)}
        onClick={() => {
          close()
          onNavigate()
        }}
      >
        <Icon name={item.icon} />
        <span>{item.label}</span>
      </a>
    ))}
  </div>
)

const nameOf = (repo: string): string => repo.slice(repo.indexOf('/') + 1)

const PinnedFlyout = ({
  pins,
  onNavigate,
  close,
}: {
  pins: string[]
  onNavigate: () => void
  close: () => void
}) => (
  <div className="flyout" role="menu" aria-label="Pinned">
    {pins.map((repo) => (
      <a
        key={repo}
        role="menuitem"
        className="menu-item"
        href={href({ name: 'runs', repo })}
        onClick={() => {
          close()
          onNavigate()
        }}
      >
        <Icon name="star" />
        <span>{repo}</span>
      </a>
    ))}
  </div>
)

const PinnedRepo = ({
  repo,
  card,
  onNavigate,
}: {
  repo: string
  card: RepoCardData | undefined
  onNavigate: () => void
}) => {
  const dispatch = useAppDispatch()
  return (
    <li className="nav-pin">
      <a className="nav-item" href={href({ name: 'runs', repo })} onClick={onNavigate} aria-label={repo}>
        <span className={`health-dot is-${card?.health ?? 'unknown'}`} aria-hidden />
        <span className="nav-label">
          <span className="dt-owner">{repo.slice(0, repo.indexOf('/') + 1)}</span>
          {nameOf(repo)}
        </span>
      </a>
      <Button
        variant="ghost"
        icon="star"
        className="pin-btn is-pinned"
        aria-label={`Unpin ${repo}`}
        onClick={() => dispatch(togglePin(repo))}
      />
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
  const choices = useSectionChoices()
  const repo = repoOf(route) || remembered
  const counts = navCounts(repos)
  const active = navIdOf(route)
  const activeSection = sectionOf(active)
  const cards = new Map(repos.map((r) => [r.repo, r]))
  const recent = recentRuns(repos, RECENT_RUNS)
  const targetOf = (item: NavItem) => href(navRoute(item.id, repo))

  return (
    <nav className="side-scroll" aria-label="Primary">
      {pins.length > 0 && expanded ? (
        <section className="nav-group">
          <h3 className="nav-heading nav-title is-static">Pinned</h3>
          <ul className="nav-list">
            {pins.map((p) => (
              <PinnedRepo key={p} repo={p} card={cards.get(p)} onNavigate={onNavigate} />
            ))}
          </ul>
        </section>
      ) : null}
      {pins.length > 0 && !expanded ? (
        <section className="nav-group">
          <hr className="nav-rule" />
          <Popover
            label="Pinned"
            tip="Pinned"
            placement="right"
            caret={false}
            triggerClassName="nav-item nav-group-btn"
            trigger={<Icon name="star" />}
          >
            {(close) => <PinnedFlyout pins={pins} onNavigate={onNavigate} close={close} />}
          </Popover>
        </section>
      ) : null}
      {visibleSections(isAdmin).map((s) => {
        const open = isSectionOpen(choices, s.id, activeSection)
        return (
          <Section
            key={s.id}
            id={s.id}
            title={s.title}
            icon={s.icon}
            open={open}
            locked={s.id === activeSection}
            expanded={expanded}
            flyout={(close) => (
              <FlyoutLinks
                section={s}
                route={targetOf}
                active={active}
                onNavigate={onNavigate}
                close={close}
              />
            )}
          >
            {s.items.map((item) => (
              <NavLink
                key={item.id}
                item={item}
                active={item.id === active}
                target={targetOf(item)}
                count={counts[item.id]}
                expanded={expanded}
                onNavigate={onNavigate}
              />
            ))}
          </Section>
        )
      })}
      {expanded && recent.length > 0 ? (
        <Section
          id="recent"
          title="Recent runs"
          icon="clock"
          open={isSectionOpen(choices, 'recent', activeSection)}
          locked={false}
          expanded
          flyout={() => null}
        >
          {recent.map((r) => (
            <RecentRun key={`${r.repo}/${r.id}/${r.attempt}`} run={r} onNavigate={onNavigate} />
          ))}
        </Section>
      ) : null}
    </nav>
  )
}
