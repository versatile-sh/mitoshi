import { go } from '../../app/navigate'
import { readsVariables, repoVariableKeys } from '../../app/pageFilters'
import { href, type RepoTab } from '../../app/route'
import { nameOf } from '../../lib/repo'
import { VariablesBar } from '../../shell/VariablesBar'
import { SectionTabs } from '../../ui'
import { useOverviewData } from '../overview/api'
import { sectionsOf, SCOPE } from './tabs'
import { useTabsAhead } from './tabsAhead'

/** The tabs of a repository, with its filters at the end of the strip on the tabs that read them. */
export const RepoTabs = ({ repo, tab }: { repo: string; tab: RepoTab }) => {
  const open = useOverviewData()?.repos.find((r) => r.repo === repo)?.open_prs
  const aim = useTabsAhead(repo, tab)
  return (
    <SectionTabs
      label={`${nameOf(repo)} sections`}
      base={SCOPE}
      value={tab}
      sections={sectionsOf(repo, open)}
      onChange={(t) => {
        go(href({ name: 'repo', repo, tab: t }))
      }}
      onAim={aim}
      tools={readsVariables(tab) ? <VariablesBar keys={repoVariableKeys} repo={repo} /> : undefined}
    />
  )
}
