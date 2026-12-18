import type { ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, repoOf, useRoute } from '../app/route'
import { openBrowser, openEditor, toggleFavourite } from '../app/workspaceSlice'
import { useActiveOrg, useLens, useLensRepos } from '../features/workspace/org'
import { categoryById, orgLabel, sameRepo, type Lens } from '../lib/workspace'
import type { RepoCardData } from '../features/overview/types'
import { relative } from '../lib/format'
import { useNow } from '../lib/now'
import {
  Badge,
  Button,
  Collapse,
  Icon,
  Popover,
  RepoName,
  RouteLink,
  SideTip,
  StatusIcon,
  iconOr,
  type IconName,
} from '../ui'
import type { RunSummary } from '../model/types'
import { navCounts, recentRuns, type NavCount } from './counts'
import { navIdOf, navRoute, sectionOf, visibleSections, type NavItem, type NavSection } from './nav'
import { isSectionOpen, setSectionOpen, useSectionChoices } from './sections'

const RECENT_RUNS = 3
const LENS_ROWS = 8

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
      <Collapse open={open} id={bodyId}>
        <ul className="nav-list">{children}</ul>
      </Collapse>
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
        <RouteLink
          {...bind}
          className={active ? 'nav-item is-active' : 'nav-item'}
          to={target}
          current={active}
          aria-label={count ? `${item.label}, ${count.value} ${count.label}` : item.label}
          onNavigate={onNavigate}
        >
          <Icon name={item.icon} />
          {expanded ? <span className="nav-label">{item.label}</span> : null}
          {count ? (
            <span className="nav-count">
              <Badge tone={count.tone}>{count.value}</Badge>
            </span>
          ) : null}
        </RouteLink>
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
      <RouteLink
        key={item.id}
        role="menuitem"
        className={item.id === active ? 'menu-item is-active' : 'menu-item'}
        to={route(item)}
        onNavigate={() => {
          close()
          onNavigate()
        }}
      >
        <Icon name={item.icon} />
        <span>{item.label}</span>
      </RouteLink>
    ))}
  </div>
)

const RepoFlyout = ({
  title,
  icon,
  repos,
  onNavigate,
  close,
}: {
  title: string
  icon: IconName
  repos: string[]
  onNavigate: () => void
  close: () => void
}) => (
  <div className="flyout" role="menu" aria-label={title}>
    {repos.map((repo) => (
      <RouteLink
        key={repo}
        role="menuitem"
        className="menu-item"
        to={href({ name: 'runs', repo })}
        onNavigate={() => {
          close()
          onNavigate()
        }}
      >
        <Icon name={icon} />
        <span>
          <RepoName repo={repo} />
        </span>
      </RouteLink>
    ))}
  </div>
)

const LensRepo = ({
  repo,
  card,
  favourite,
  onNavigate,
}: {
  repo: string
  card: RepoCardData | undefined
  favourite: boolean
  onNavigate: () => void
}) => {
  const dispatch = useAppDispatch()
  return (
    <li className="nav-pin">
      <RouteLink
        className="nav-item"
        to={href({ name: 'runs', repo })}
        onNavigate={onNavigate}
        aria-label={repo}
      >
        <span className={`health-dot is-${card?.health ?? 'unknown'}`} aria-hidden />
        <span className="nav-label">
          <RepoName repo={repo} />
        </span>
      </RouteLink>
      <Button
        variant="ghost"
        icon="star"
        className={favourite ? 'pin-btn is-pinned' : 'pin-btn'}
        aria-label={favourite ? `Remove ${repo} from favourites` : `Add ${repo} to favourites`}
        aria-pressed={favourite}
        onClick={() => dispatch(toggleFavourite(repo))}
      />
    </li>
  )
}

const RecentRun = ({ run, onNavigate }: { run: RunSummary; onNavigate: () => void }) => {
  const now = useNow()
  return (
    <li>
      <RouteLink
        className="nav-item nav-run"
        to={href({ name: 'run', repo: run.repo, id: run.id, attempt: run.attempt })}
        onNavigate={onNavigate}
      >
        <StatusIcon status={run.status} conclusion={run.conclusion} />
        <span className="nav-label">{run.title || run.workflow}</span>
        <span className="nav-when mono">{relative(run.created_at, now).replace(' ago', '')}</span>
      </RouteLink>
    </li>
  )
}

type LensView = { title: string; icon: IconName; category: string | null }

const viewOf = (lens: Lens, name: string | undefined, icon: string | undefined): LensView =>
  lens.kind === 'category'
    ? { title: name ?? 'Repositories', icon: iconOr(icon ?? ''), category: lens.id }
    : { title: 'Favourites', icon: 'star', category: null }

const LensSection = ({
  expanded,
  view,
  org,
  rows,
  total,
  cards,
  favourites,
  onNavigate,
}: {
  expanded: boolean
  view: LensView
  org: string
  rows: string[]
  total: number
  cards: Map<string, RepoCardData>
  favourites: string[]
  onNavigate: () => void
}) => {
  const dispatch = useAppDispatch()
  if (!expanded)
    return rows.length === 0 ? null : (
      <section className="nav-group">
        <hr className="nav-rule" />
        <Popover
          label={view.title}
          tip={view.title}
          placement="right"
          caret={false}
          triggerClassName="nav-item nav-group-btn"
          trigger={<Icon name={view.icon} />}
        >
          {(close) => (
            <RepoFlyout
              title={view.title}
              icon={view.icon}
              repos={rows}
              onNavigate={onNavigate}
              close={close}
            />
          )}
        </Popover>
      </section>
    )
  return (
    <section className="nav-group">
      <div className="nav-heading-row">
        <h3 className="nav-heading nav-title is-static">{view.title}</h3>
        {view.category !== null ? (
          <Button
            variant="ghost"
            icon="sliders"
            className="nav-edit"
            aria-label={`Edit ${view.title}`}
            onClick={() => dispatch(openEditor(view.category))}
          />
        ) : null}
      </div>
      {rows.length === 0 ? (
        <p className="nav-empty muted">
          {view.category === null
            ? `Star a repository of ${orgLabel(org)} to keep it here.`
            : 'No repositories in this category yet.'}
        </p>
      ) : (
        <ul className="nav-list">
          {rows.map((r) => (
            <LensRepo
              key={r}
              repo={r}
              card={cards.get(r)}
              favourite={favourites.some((f) => sameRepo(f, r))}
              onNavigate={onNavigate}
            />
          ))}
        </ul>
      )}
      {total > rows.length ? (
        <button type="button" className="nav-more" onClick={() => dispatch(openBrowser())}>
          Show all {total}
        </button>
      ) : null}
    </section>
  )
}

export const SidebarNav = ({ expanded, isAdmin, repos, onNavigate }: Props) => {
  const remembered = useAppSelector((s) => s.ui.repo)
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const route = useRoute(remembered)
  const choices = useSectionChoices()
  const org = useActiveOrg()
  const lens = useLens()
  const listed = useLensRepos()
  const repo = repoOf(route) || remembered
  const category = lens.kind === 'category' ? categoryById(prefs, lens.id) : undefined
  const view = viewOf(lens, category?.name, category?.icon)
  const picked =
    lens.kind === 'all' ? listed.filter((r) => prefs.favourites.some((f) => sameRepo(f, r))) : listed
  const rows = picked.slice(0, LENS_ROWS)
  const scoped = lens.kind === 'all' ? repos : repos.filter((r) => listed.some((x) => sameRepo(x, r.repo)))
  const counts = navCounts(scoped)
  const active = navIdOf(route)
  const activeSection = sectionOf(active)
  const cards = new Map(repos.map((r) => [r.repo, r]))
  const recent = recentRuns(scoped, RECENT_RUNS)
  const targetOf = (item: NavItem) => href(navRoute(item.id, repo))

  return (
    <nav className="side-scroll fade-end" aria-label="Primary">
      {lens.kind !== 'all' || rows.length > 0 ? (
        <LensSection
          expanded={expanded}
          view={view}
          org={org}
          rows={rows}
          total={picked.length}
          cards={cards}
          favourites={prefs.favourites}
          onNavigate={onNavigate}
        />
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
