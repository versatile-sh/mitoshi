import { useMemo, useState, type KeyboardEvent } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { go } from '../app/navigate'
import { href, useRoute } from '../app/route'
import { setRepo } from '../app/uiSlice'
import { closeBrowser, toggleFavourite } from '../app/workspaceSlice'
import { RepoMark } from '../features/fleet/RepoMark'
import { useActiveOrg, useAllRepos } from '../features/workspace/org'
import { MOTION } from '../lib/motion'
import { nameOf } from '../lib/repo'
import { isFavourite, orgLabel, scopeRepos, type Scope } from '../lib/workspace'
import { Icon, Kbd, Palette, useLinger, type IconName, type PaletteItem, type PalettePlacement } from '../ui'
import { openerSelector } from './browserOpener'
import { navModeOf } from './layout'
import { rank } from './palette'
import { useViewport } from './useViewport'

type Chip = { scope: Scope; icon: IconName; title: string }

const CHIPS: Chip[] = [
  { scope: 'all', icon: 'grid', title: 'All' },
  { scope: 'favourites', icon: 'star', title: 'Favourites' },
]

const FAVOURITES = 'Favourites'
const REST = 'Repositories'

const emptyText = (scope: Scope, org: string): string =>
  scope === 'all'
    ? `No repository of ${orgLabel(org)} matches`
    : 'No favourite matches. Star a repository to keep it here.'

const keepKeys = (e: KeyboardEvent<HTMLElement>): void => {
  if (e.key === 'Enter' || e.key === ' ') e.stopPropagation()
}

const ScopeChips = ({ current, onPick }: { current: Scope; onPick: (scope: Scope) => void }) => (
  <div className="scope-chips" role="group" aria-label="Show" onKeyDown={keepKeys}>
    {CHIPS.map((c) => (
      <button
        key={c.scope}
        type="button"
        className={c.scope === current ? 'scope-chip is-active' : 'scope-chip'}
        aria-pressed={c.scope === current}
        onClick={() => onPick(c.scope)}
      >
        <Icon name={c.icon} size={14} />
        <span>{c.title}</span>
      </button>
    ))}
  </div>
)

/** Where the browser opens: hung from the button that opened it, beside the rail, or as a sheet on a phone. */
const useBrowserPlacement = (): PalettePlacement => {
  const from = useAppSelector((s) => s.workspace.browserFrom)
  const collapsed = useAppSelector((s) => s.ui.sidebarCollapsed)
  const mode = navModeOf(useViewport(), collapsed)
  if (mode === 'drawer') return { kind: 'sheet' }
  return {
    kind: 'anchored',
    to: openerSelector(from),
    side: mode === 'rail' && from === 'switcher' ? 'right' : 'bottom',
  }
}

/** The place to find a repository of the organization: search it, star it, hang from the button that opened it. */
export const RepoBrowser = () => {
  const dispatch = useAppDispatch()
  const open = useAppSelector((s) => s.workspace.browserOpen)
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const org = useActiveOrg()
  const all = useAllRepos()
  const placement = useBrowserPlacement()
  const [query, setQuery] = useState('')
  const [scope, setScope] = useState<Scope>('all')
  const shown = useLinger(open, MOTION.out)
  if (!shown && query !== '') setQuery('')
  const items = useMemo<PaletteItem[]>(() => {
    const goTo = (repo: string) => () => {
      dispatch(setRepo(repo))
      go(href({ name: 'repo', repo, tab: route.name === 'repo' ? route.tab : 'overview' }))
    }
    return scopeRepos(all, scope, prefs, org)
      .map((repo) => {
        const label = nameOf(repo)
        const favourite = isFavourite(prefs, repo)
        const item: PaletteItem = {
          id: repo,
          group: favourite ? FAVOURITES : REST,
          label,
          icon: 'repo',
          mark: <RepoMark repo={repo} size="sm" />,
          ...(favourite ? { trailing: <Icon name="star" className="fav-mark" label="Favourite" /> } : {}),
          onSelect: goTo(repo),
        }
        return { item, score: rank(query, label), favourite }
      })
      .filter((x) => x.score !== null)
      .toSorted((a, b) => Number(b.favourite) - Number(a.favourite) || (a.score ?? 0) - (b.score ?? 0))
      .map((x) => x.item)
  }, [all, scope, prefs, org, query, route, dispatch])
  const onItemKey = (e: KeyboardEvent<HTMLElement>, highlighted: string | null) => {
    if (e.altKey && e.code === 'KeyS' && highlighted) {
      e.preventDefault()
      dispatch(toggleFavourite(highlighted))
    }
  }
  return (
    <Palette
      open={open}
      onClose={() => dispatch(closeBrowser())}
      label="Browse repositories"
      placeholder={`Search ${orgLabel(org)}`}
      query={query}
      onQuery={setQuery}
      items={items}
      emptyText={emptyText(scope, org)}
      onItemKey={onItemKey}
      placement={placement}
      header={<ScopeChips current={scope} onPick={setScope} />}
      foot={(highlighted) => (
        <span className="browse-foot">
          <Kbd>Alt</Kbd> <Kbd>S</Kbd>
          <button
            type="button"
            className="browse-fav"
            disabled={!highlighted}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => highlighted && dispatch(toggleFavourite(highlighted))}
          >
            {highlighted && isFavourite(prefs, highlighted) ? 'Remove favourite' : 'Favourite'}
          </button>
        </span>
      )}
    />
  )
}
