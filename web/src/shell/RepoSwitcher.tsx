import { useAppDispatch, useAppSelector } from '../app/hooks'
import { go } from '../app/navigate'
import { href, repoOf, useRoute } from '../app/route'
import { setRepo } from '../app/uiSlice'
import { ownerOf } from '../lib/repo'
import { useRepoList } from '../features/fleet/api'
import { isLocalRepo } from '../features/fleet/derive'
import { RepoMark } from '../features/fleet/RepoMark'
import { Avatar, Icon, Picker, RepoName, type PickerOption } from '../ui'

const ALL = '__repos'
const LOCAL = '__local'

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
      mark: <RepoMark repo={r} size="sm" />,
      label: <RepoName repo={r} />,
    })),
    { value: LOCAL, text: 'Local runs', icon: 'terminal', group: 'local' },
  ]
  const choose = (value: string) => {
    onNavigate?.()
    if (value === ALL) go(href({ name: 'overview' }))
    else if (value === LOCAL) go(href({ name: 'local' }))
    else {
      dispatch(setRepo(value))
      go(href({ name: 'repo', repo: value, tab: route.name === 'repo' ? route.tab : 'overview' }))
    }
  }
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
          {current ? <RepoMark repo={current} /> : <Avatar name="Mitoshi" />}
          {expanded ? (
            <>
              <span className="switcher-name">
                {current ? <RepoName repo={current} /> : 'All repositories'}
              </span>
              <Icon name="selector" size={14} />
            </>
          ) : null}
        </>
      }
    />
  )
}
