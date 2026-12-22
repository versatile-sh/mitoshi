import { useRef } from 'react'
import { useAppDispatch } from '../app/hooks'
import { href, useRoute } from '../app/route'
import { openRepoPalette } from '../app/uiSlice'
import { toggleFavourite } from '../app/workspaceSlice'
import { useFavouriteRepos } from '../features/workspace/org'
import { FollowingNav } from '../features/follow/FollowingNav'
import type { RepoCardData } from '../features/overview/types'
import { Badge, Button, Icon, RepoName, RouteLink, Tooltip, useSlide } from '../ui'
import { navCounts, type NavCount } from './counts'
import { navGroups, navIdOf, navRoute, type NavItem } from './nav'

const FAVOURITE_ROWS = 8
const MARKS = ['::before', '::after'] as const

type Props = {
  expanded: boolean
  repos: RepoCardData[]
  onNavigate: () => void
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
    <Tooltip
      title={count ? `${item.label} · ${count.value} ${count.label}` : item.label}
      placement="right"
      disabled={expanded}
    >
      {(bind) => (
        <RouteLink
          className={active ? 'nav-item is-active' : 'nav-item'}
          to={target}
          current={active}
          onNavigate={onNavigate}
          {...bind}
        >
          <Icon name={item.icon} />
          <span className="nav-label">{item.label}</span>
          {count ? (
            <>
              <span className="nav-count" aria-hidden>
                <Badge tone={count.tone}>{count.value}</Badge>
              </span>
              <span className={`badge tone-${count.tone} nav-dot`} aria-hidden />
              <span className="visually-hidden">
                {count.value} {count.label}
              </span>
            </>
          ) : null}
        </RouteLink>
      )}
    </Tooltip>
  </li>
)

const Heading = ({ children }: { children: string }) => (
  <h3 className="nav-heading">
    <span className="nav-title">{children}</span>
  </h3>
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
      <Tooltip title={repo} placement="right" disabled={expanded}>
        {(bind) => (
          <RouteLink className="nav-item" to={href({ name: 'runs', repo })} onNavigate={onNavigate} {...bind}>
            <span className="nav-glyph" aria-hidden>
              <span className={`health-dot is-${card?.health ?? 'unknown'}`} />
            </span>
            <span className="nav-label">
              <RepoName repo={repo} />
            </span>
          </RouteLink>
        )}
      </Tooltip>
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
      <Heading>Favourites</Heading>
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

const targetOf = (item: NavItem) => href(navRoute(item.id))

export const SidebarNav = ({ expanded, repos, onNavigate }: Props) => {
  const route = useRoute()
  const favourites = useFavouriteRepos()
  const rows = favourites.slice(0, FAVOURITE_ROWS)
  const counts = navCounts(repos)
  const active = navIdOf(route)
  const cards = new Map(repos.map((r) => [r.repo, r]))
  const list = useRef<HTMLElement>(null)
  useSlide(list, '.nav-item.is-active', MARKS, active)

  return (
    <nav className="side-scroll fade-end" aria-label="Primary" ref={list}>
      {navGroups.map((g) => (
        <section key={g.id} className="nav-group">
          {g.label ? <Heading>{g.label}</Heading> : null}
          <ul className="nav-list">
            {g.items.map((item) => (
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
          </ul>
        </section>
      ))}
      <FollowingNav expanded={expanded} onNavigate={onNavigate} />
      {favourites.length > 0 ? (
        <FavouritesSection
          expanded={expanded}
          rows={rows}
          total={favourites.length}
          cards={cards}
          onNavigate={onNavigate}
        />
      ) : null}
    </nav>
  )
}
