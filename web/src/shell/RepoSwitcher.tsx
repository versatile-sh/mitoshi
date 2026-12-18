import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, repoOf, useRoute } from '../app/route'
import { setRepo } from '../app/uiSlice'
import { useRepoList } from '../features/fleet/api'
import { isLocalRepo } from '../features/fleet/derive'
import { Avatar, Icon, Picker, type PickerOption } from '../ui'

const ALL = '__repos'
const LOCAL = '__local'

const ownerOf = (repo: string): string => (repo.includes('/') ? repo.slice(0, repo.indexOf('/')) : repo)
const nameOf = (repo: string): string => (repo.includes('/') ? repo.slice(repo.indexOf('/') + 1) : repo)

const byOwner = (a: string, b: string): number =>
  Number(isLocalRepo(a)) - Number(isLocalRepo(b)) || a.localeCompare(b)

export const RepoSwitcher = ({ expanded, onNavigate }: { expanded: boolean; onNavigate?: () => void }) => {
  const dispatch = useAppDispatch()
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const repos = useRepoList().toSorted(byOwner)
  const current = repoOf(route) ?? ''
  const options: PickerOption[] = [
    { value: ALL, text: 'All repositories (fleet)', icon: 'grid' },
    ...repos.map((r) => ({
      value: r,
      text: r,
      group: ownerOf(r),
      icon: 'repo' as const,
      label: (
        <>
          <span className="dt-owner">{ownerOf(r)}/</span>
          {nameOf(r)}
        </>
      ),
    })),
    { value: LOCAL, text: 'Local runs', icon: 'terminal', group: 'local' },
  ]
  const choose = (value: string) => {
    onNavigate?.()
    if (value === ALL) location.hash = href({ name: 'overview' })
    else if (value === LOCAL) location.hash = href({ name: 'local' })
    else {
      dispatch(setRepo(value))
      location.hash = href({ name: 'repo', repo: value, tab: route.name === 'repo' ? route.tab : 'overview' })
    }
  }
  const owner = current ? ownerOf(current) : 'Mitoshi'
  return (
    <Picker
      label="Switch repository"
      {...(expanded ? {} : { tip: current || 'Switch repository' })}
      triggerClassName="switcher-btn"
      options={options}
      value={current || ALL}
      onSelect={choose}
      searchable
      placeholder="Find a repository"
      emptyText="No followed repository matches"
      placement={expanded ? 'start' : 'right'}
      caret={false}
      trigger={
        <>
          <Avatar name={owner} />
          {expanded ? (
            <>
              <span className="switcher-name">
                {current ? (
                  <>
                    <span className="dt-owner">{ownerOf(current)}/</span>
                    {nameOf(current)}
                  </>
                ) : (
                  'All repositories'
                )}
              </span>
              <Icon name="selector" size={14} />
            </>
          ) : null}
        </>
      }
    />
  )
}
