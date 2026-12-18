import { useMemo, useState, type KeyboardEvent } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { go } from '../app/navigate'
import { href, useRoute } from '../app/route'
import { setRepo } from '../app/uiSlice'
import { closeBrowser, openEditor, setLens, toggleFavourite } from '../app/workspaceSlice'
import { RepoMark } from '../features/fleet/RepoMark'
import { useActiveOrg, useAllRepos, useCategories, useLens } from '../features/workspace/org'
import { MOTION } from '../lib/motion'
import { nameOf } from '../lib/repo'
import {
  ALL_LENS,
  categoryById,
  categoryNamesOf,
  isFavourite,
  lensKey,
  lensRepos,
  orgLabel,
  type Lens,
} from '../lib/workspace'
import { Button, Icon, Kbd, Palette, iconOr, useLinger, type IconName, type PaletteItem } from '../ui'
import { rank } from './palette'

type Chip = { key: string; lens: Lens; icon: IconName; title: string }

const FAVOURITES = 'Favourites'
const REST = 'Repositories'

const emptyText = (lens: Lens, org: string): string =>
  lens.kind === 'all'
    ? `No repository of ${orgLabel(org)} matches`
    : lens.kind === 'favourites'
      ? 'No favourite matches. Star a repository to keep it here.'
      : 'No repository of this category matches. Show all to search the whole organization.'

const keepKeys = (e: KeyboardEvent<HTMLElement>): void => {
  if (e.key === 'Enter' || e.key === ' ') e.stopPropagation()
}

const LensChips = ({ chips, current }: { chips: Chip[]; current: string }) => {
  const dispatch = useAppDispatch()
  return (
    <div className="lens-chips" role="group" aria-label="Show">
      {chips.map((c) => (
        <button
          key={c.key}
          type="button"
          className={c.key === current ? 'lens-chip is-active' : 'lens-chip'}
          aria-pressed={c.key === current}
          onClick={() => dispatch(setLens(c.lens))}
        >
          <Icon name={c.icon} size={14} />
          <span>{c.title}</span>
        </button>
      ))}
    </div>
  )
}

/** The place to find a repository of the organization: search it, star it, narrow it by category. */
export const RepoBrowser = () => {
  const dispatch = useAppDispatch()
  const open = useAppSelector((s) => s.workspace.browserOpen)
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const org = useActiveOrg()
  const lens = useLens()
  const categories = useCategories()
  const all = useAllRepos()
  const [query, setQuery] = useState('')
  const shown = useLinger(open, MOTION.out)
  if (!shown && query !== '') setQuery('')
  const current = lensKey(lens)
  const category = lens.kind === 'category' ? categoryById(prefs, lens.id) : undefined
  const chips = useMemo<Chip[]>(
    () => [
      { key: lensKey(ALL_LENS), lens: ALL_LENS, icon: 'grid', title: 'All' },
      { key: 'favourites', lens: { kind: 'favourites' }, icon: 'star', title: FAVOURITES },
      ...categories.map((c) => ({
        key: lensKey({ kind: 'category', id: c.id }),
        lens: { kind: 'category', id: c.id } as const,
        icon: iconOr(c.icon),
        title: c.name,
      })),
    ],
    [categories],
  )
  const items = useMemo<PaletteItem[]>(() => {
    const rest = category?.name ?? REST
    const goTo = (repo: string) => () => {
      dispatch(setRepo(repo))
      go(href({ name: 'repo', repo, tab: route.name === 'repo' ? route.tab : 'overview' }))
    }
    return lensRepos(all, lens, prefs, org)
      .map((repo) => {
        const detail = categoryNamesOf(prefs, repo, org).join(', ')
        const label = nameOf(repo)
        const favourite = isFavourite(prefs, repo)
        const item: PaletteItem = {
          id: repo,
          group: favourite ? FAVOURITES : rest,
          label,
          icon: 'repo',
          mark: <RepoMark repo={repo} size="sm" />,
          ...(detail ? { detail } : {}),
          ...(favourite ? { trailing: <Icon name="star" className="fav-mark" label="Favourite" /> } : {}),
          onSelect: goTo(repo),
        }
        return { item, score: rank(query, label, detail), favourite }
      })
      .filter((x) => x.score !== null)
      .toSorted((a, b) => Number(b.favourite) - Number(a.favourite) || (a.score ?? 0) - (b.score ?? 0))
      .map((x) => x.item)
  }, [all, lens, prefs, org, query, category, route, dispatch])
  const onItemKey = (e: KeyboardEvent<HTMLElement>, highlighted: string | null) => {
    if (e.altKey && e.code === 'KeyS' && highlighted) {
      e.preventDefault()
      dispatch(toggleFavourite(highlighted))
    }
  }
  const edit = (id: string | null) => {
    dispatch(closeBrowser())
    dispatch(openEditor(id))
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
      emptyText={emptyText(lens, org)}
      onItemKey={onItemKey}
      header={
        <div className="browse-head" onKeyDown={keepKeys}>
          <LensChips chips={chips} current={current} />
          <span className="browse-actions">
            {category ? (
              <Button
                variant="ghost"
                icon="sliders"
                aria-label={`Edit ${category.name}`}
                onClick={() => edit(category.id)}
              />
            ) : null}
            <Button variant="ghost" icon="plus" aria-label="New category" onClick={() => edit(null)} />
          </span>
        </div>
      }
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
