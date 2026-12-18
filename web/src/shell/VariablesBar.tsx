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
import { Button, MultiSelect } from '../ui'

const scopeKeys: VarKey[] = variableKeys.filter((k) => k !== 'repo')

const filtered: ReadonlySet<RepoTab> = new Set(['pipelines', 'insights', 'failures', 'logs', 'trends'])

export const variablesFor = (route: Route): VarKey[] => {
  if (route.name === 'repos') return ['repo']
  if (route.name === 'overview') return [...variableKeys]
  return route.name === 'repo' && filtered.has(route.tab) ? scopeKeys : []
}

type Options = Record<VarKey, string[]>

const Chips = ({ keys, options }: { keys: VarKey[]; options: Options }) => {
  const vars = useUrlVariables()
  return (
    <div className="vars" role="group" aria-label="Dashboard variables">
      {keys.map((k) => (
        <MultiSelect
          key={k}
          label={variableLabel[k]}
          options={options[k]}
          value={vars[k]}
          onChange={(v) => setVariable(k, v)}
        />
      ))}
      {activeCount(vars) > 0 ? (
        <Button variant="ghost" icon="x" onClick={clearVariables}>
          Clear variables
        </Button>
      ) : null}
    </div>
  )
}

const optionsOf = (repos: string[], f: Facets): Options => ({ repo: repos.toSorted(), ...f })

const FleetBar = ({ keys }: { keys: VarKey[] }) => {
  const { all, repos } = useFleetRuns()
  return <Chips keys={keys} options={optionsOf(repos, facets(all))} />
}

const RepoBar = ({ keys, repo }: { keys: VarKey[]; repo: string }) => {
  const { data } = useRunsQuery({ repo })
  return <Chips keys={keys} options={optionsOf([repo], facets(data ?? []))} />
}

/** Variable chips; with a repository the options come from that repository only. */
export const VariablesBar = ({ keys, repo }: { keys: VarKey[]; repo?: string }) =>
  repo ? <RepoBar keys={keys} repo={repo} /> : <FleetBar keys={keys} />
