import { useRunsQuery } from '../api/api'
import type { RepoTab, Route } from '../app/route'
import {
  activeCount,
  clearVariables,
  setVariable,
  useUrlVariables,
  variableLabel,
  type VarKey,
  variableKeys,
} from '../app/variables'
import { useFleetRuns } from '../features/fleet/api'
import { facets } from '../features/fleet/derive'
import type { Facets } from '../features/fleet/types'
import { refClasses, refLabel } from '../lib/refClass'
import { Button, MultiSelect } from '../ui'
import { SavedViews } from './SavedViews'

/** The variable keys of one open repository: every key but the repository itself. */
export const repoVariableKeys: VarKey[] = variableKeys.filter((k) => k !== 'repo')

const filtered: ReadonlySet<RepoTab> = new Set(['runs', 'insights', 'failures', 'logs', 'trends'])

/** Whether a tab of an open repository reads the variables, so its header shows the chips. */
export const readsVariables = (tab: RepoTab): boolean => filtered.has(tab)

/** The variable keys the shell bar offers for a route; an open repository carries its own in its header. */
export const variablesFor = (route: Route): VarKey[] => {
  if (route.name === 'repos') return ['repo']
  if (route.name === 'failures') return ['repo', 'workflow']
  if (route.name === 'pick' && route.tab === 'insights') return ['repo', 'workflow']
  if (route.name === 'overview') return [...variableKeys]
  return []
}

type Options = Record<VarKey, string[]>

type BarProps = { keys: VarKey[]; disabled?: boolean }

const Chips = ({ keys, options, disabled }: BarProps & { options: Options }) => {
  const vars = useUrlVariables()
  return (
    <div className="vars" role="group" aria-label="Dashboard variables" inert={disabled === true}>
      {keys.map((k) => (
        <MultiSelect
          key={k}
          label={variableLabel[k]}
          options={options[k]}
          value={vars[k]}
          onChange={(v) => setVariable(k, v)}
          {...(k === 'ref' ? { labels: refLabel } : {})}
        />
      ))}
      <SavedViews keys={keys} />
      {activeCount(vars) > 0 ? (
        <Button variant="ghost" icon="x" onClick={clearVariables}>
          Clear variables
        </Button>
      ) : null}
    </div>
  )
}

const optionsOf = (repos: string[], f: Facets): Options => ({
  repo: repos.toSorted(),
  ...f,
  ref: [...refClasses],
})

const FleetBar = ({ keys }: BarProps) => {
  const { all, repos } = useFleetRuns()
  return <Chips keys={keys} options={optionsOf(repos, facets(all))} />
}

const RepoBar = ({ keys, repo, disabled }: BarProps & { repo: string }) => {
  const { currentData } = useRunsQuery({ repo }, { skip: disabled === true })
  return (
    <Chips keys={keys} disabled={disabled === true} options={optionsOf([repo], facets(currentData ?? []))} />
  )
}

/** Variable chips, or nothing when there are no keys; with a repository the options come from that repository only, and `disabled` makes the chips inert and stops their query. */
export const VariablesBar = ({ keys, repo, disabled }: BarProps & { repo?: string }) =>
  keys.length === 0 ? null : repo ? (
    <RepoBar keys={keys} repo={repo} disabled={disabled === true} />
  ) : (
    <FleetBar keys={keys} />
  )
