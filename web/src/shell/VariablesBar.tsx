import {
  activeCount,
  clearVariables,
  setVariable,
  useVariables,
  variableKeys,
  variableLabel,
  type VarKey,
} from '../app/variables'
import type { RouteName } from '../app/route'
import { facets } from '../features/fleet/derive'
import { useFleetRuns } from '../features/fleet/api'
import { Button, MultiSelect } from '../ui'

const allKeys: VarKey[] = [...variableKeys]

const keysFor: Partial<Record<RouteName, VarKey[]>> = {
  overview: allKeys,
  insights: allKeys,
  failures: allKeys,
  logs: allKeys,
  trends: allKeys,
  repos: ['repo'],
  runs: ['workflow', 'branch', 'event', 'actor'],
}

export const variablesFor = (route: RouteName): VarKey[] => keysFor[route] ?? []

export const VariablesBar = ({ keys }: { keys: VarKey[] }) => {
  const vars = useVariables()
  const { all, repos } = useFleetRuns()
  const f = facets(all)
  const options: Record<VarKey, string[]> = { repo: repos.toSorted(), ...f }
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
