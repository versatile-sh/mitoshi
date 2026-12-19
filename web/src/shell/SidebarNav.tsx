import type { ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, repoOf, useRoute } from '../app/route'
import { openRepoPalette } from '../app/uiSlice'
import { toggleFavourite } from '../app/workspaceSlice'
import { useFavouriteRepos } from '../features/workspace/org'
import type { RepoCardData } from '../features/overview/types'
import { Badge, Button, Collapse, Icon, RepoName, RouteLink } from '../ui'
import { navCounts, type NavCount } from './counts'
import { navIdOf, navRoute, navSections, sectionOf, type NavItem } from './nav'
import { isSectionOpen, setSectionOpen, useSectionChoices } from './sections'

const FAVOURITE_ROWS = 8

type Props = {
  expanded: boolean
  repos: RepoCardData[]
  onNavigate: () => void
}

type SectionProps = {
  id: string
  title: string | null
  open: boolean
  locked: boolean
  expanded: boolean
  children: ReactNode
}

const Section = ({ id, title, open, locked, expanded, children }: SectionProps) => {
  if (!title) {
    return (
      <section className="nav-group">
        <ul className="nav-list">{children}</ul>
      </section>
    )
  }
  const bodyId = `nav-${id}`
  return (
    <section className="nav-group">
      <h3 className="nav-heading" inert={!expanded}>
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
      <Collapse open={open || !expanded} id={bodyId}>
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
    <RouteLink
      className={active ? 'nav-item is-active' : 'nav-item'}
      to={target}
      current={active}
      aria-label={count ? `${item.label}, ${count.value} ${count.label}` : item.label}
      onNavigate={onNavigate}
    >
      <Icon name={item.icon} />
      <span className="nav-label" aria-hidden={!expanded}>
        {item.label}
      </span>
      {count ? (
        <>
          <span className="nav-count">
            <Badge tone={count.tone}>{count.value}</Badge>
          </span>
          <span className={`badge tone-${count.tone} nav-dot`} aria-hidden />
        </>
      ) : null}
    </RouteLink>
  </li>
)

const FavouriteRepo = ({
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
  return (
    <li className="nav-pin">
      <RouteLink
        className="nav-item"
        to={href({ name: 'runs', repo })}
        onNavigate={onNavigate}
        aria-label={repo}
      >
        <span className="nav-glyph" aria-hidden>
          <span className={`health-dot is-${card?.health ?? 'unknown'}`} />
        </span>
        <span className="nav-label" aria-hidden={!expanded}>
          <RepoName repo={repo} />
        </span>
      </RouteLink>
      <Button
        variant="ghost"
        icon="star"
        className="pin-btn is-pinned"
        aria-label={`Remove ${repo} from favourites`}
        aria-pressed
        inert={!expanded}
        onClick={() => dispatch(toggleFavourite(repo))}
      />
    </li>
  )
}

const FavouritesSection = ({
  expanded,
  rows,
  total,
  cards,
  onNavigate,
}: {
  expanded: boolean
  rows: string[]
  total: number
  cards: Map<string, RepoCardData>
  onNavigate: () => void
}) => {
  const dispatch = useAppDispatch()
  return (
    <section className="nav-group">
      <h3 className="nav-heading" inert={!expanded}>
        <span className="nav-title is-static">
          <span>Favourites</span>
        </span>
      </h3>
      <ul className="nav-list">
        {rows.map((r) => (
          <FavouriteRepo key={r} repo={r} card={cards.get(r)} expanded={expanded} onNavigate={onNavigate} />
        ))}
      </ul>
      {total > rows.length ? (
        <button
          type="button"
          className="nav-more"
          inert={!expanded}
          onClick={() => dispatch(openRepoPalette())}
        >
          Show all {total}
        </button>
      ) : null}
    </section>
  )
}

export const SidebarNav = ({ expanded, repos, onNavigate }: Props) => {
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const choices = useSectionChoices()
  const favourites = useFavouriteRepos()
  const repo = repoOf(route) || remembered
  const rows = favourites.slice(0, FAVOURITE_ROWS)
  const counts = navCounts(repos)
  const active = navIdOf(route)
  const activeSection = sectionOf(active)
  const cards = new Map(repos.map((r) => [r.repo, r]))
  const targetOf = (item: NavItem) => href(navRoute(item.id, repo))

  return (
    <nav className="side-scroll fade-end" aria-label="Primary">
      {favourites.length > 0 ? (
        <FavouritesSection
          expanded={expanded}
          rows={rows}
          total={favourites.length}
          cards={cards}
          onNavigate={onNavigate}
        />
      ) : null}
      {navSections.map((s) => (
        <Section
          key={s.id}
          id={s.id}
          title={s.title}
          open={isSectionOpen(choices, s.id, activeSection)}
          locked={s.id === activeSection}
          expanded={expanded}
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
      ))}
    </nav>
  )
}
