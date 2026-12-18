import { useMemo, type KeyboardEvent } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { openEditor, setLens } from '../app/workspaceSlice'
import { useActiveOrg, useAllRepos, useCategories, useLens } from '../features/workspace/org'
import { ALL_LENS, inOrg, isFavourite, lensKey, orgLabel, sameRepo, type Lens } from '../lib/workspace'
import { Icon, SideTip, iconOr, type IconName } from '../ui'
import { OrgSwitcher } from './OrgSwitcher'

type Stop = { key: string; lens: Lens; icon: IconName; title: string; description: string }

const plural = (n: number): string => `${n} ${n === 1 ? 'repository' : 'repositories'}`

const SELECTOR = 'button[data-stop]'

const move = (e: KeyboardEvent<HTMLElement>): void => {
  const keys = ['ArrowDown', 'ArrowUp', 'Home', 'End']
  if (!keys.includes(e.key)) return
  const stops = [...e.currentTarget.querySelectorAll<HTMLButtonElement>(SELECTOR)]
  const at = stops.findIndex((b) => b === document.activeElement)
  const last = stops.length - 1
  const next =
    e.key === 'Home'
      ? 0
      : e.key === 'End'
        ? last
        : e.key === 'ArrowDown'
          ? Math.min(last, at + 1)
          : Math.max(0, at - 1)
  e.preventDefault()
  stops[next]?.focus()
}

/** The far-left bar: the organization on top, then one icon per way of looking at its repositories. */
export const WorkspaceRail = () => {
  const dispatch = useAppDispatch()
  const org = useActiveOrg()
  const lens = useLens()
  const categories = useCategories()
  const all = useAllRepos()
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const stops = useMemo<Stop[]>(() => {
    const mine = inOrg(all, org)
    const favourites = mine.filter((r) => isFavourite(prefs, r)).length
    return [
      {
        key: lensKey(ALL_LENS),
        lens: ALL_LENS,
        icon: 'grid',
        title: `All of ${orgLabel(org)}`,
        description: plural(mine.length),
      },
      ...(favourites > 0 || lens.kind === 'favourites'
        ? [
            {
              key: 'favourites',
              lens: { kind: 'favourites' } as const,
              icon: 'star' as const,
              title: 'Favourites',
              description: plural(favourites),
            },
          ]
        : []),
      ...categories.map((c) => ({
        key: lensKey({ kind: 'category', id: c.id }),
        lens: { kind: 'category', id: c.id } as const,
        icon: iconOr(c.icon),
        title: c.name,
        description: plural(mine.filter((r) => c.repos.some((x) => sameRepo(x, r))).length),
      })),
    ]
  }, [all, org, prefs, categories, lens.kind])
  const current = lensKey(lens)
  return (
    <nav className="cat-rail" aria-label="Workspace">
      <div className="rail-head">
        <OrgSwitcher />
      </div>
      <div
        className="rail-list"
        role="toolbar"
        aria-orientation="vertical"
        aria-label="Views"
        onKeyDown={move}
      >
        {stops.map((s) => {
          const active = s.key === current
          return (
            <SideTip key={s.key} title={s.title} description={s.description}>
              {(bind) => (
                <button
                  {...bind}
                  type="button"
                  data-stop=""
                  className={active ? 'rail-btn is-active' : 'rail-btn'}
                  aria-pressed={active}
                  aria-label={`${s.title}, ${s.description}`}
                  tabIndex={active ? 0 : -1}
                  onClick={() => dispatch(setLens(s.lens))}
                >
                  <Icon name={s.icon} />
                </button>
              )}
            </SideTip>
          )
        })}
        <SideTip title="New category" description="Group repositories under an icon">
          {(bind) => (
            <button
              {...bind}
              type="button"
              data-stop=""
              className="rail-btn rail-add"
              aria-label="New category"
              tabIndex={-1}
              onClick={() => dispatch(openEditor(null))}
            >
              <Icon name="plus" />
            </button>
          )}
        </SideTip>
      </div>
    </nav>
  )
}
