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
import { useMedia } from '../lib/media'
import { refClasses, refLabel } from '../lib/refClass'
import { Button, Filters, MultiSelect, type FilterField } from '../ui'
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
  if (route.name === 'pick') return ['repo', 'workflow']
  if (route.name === 'overview') return [...variableKeys]
  return []
}

const PHONE = '(max-width: 40rem)'

/** The filters that stand in the row and those behind the Filters button: the first one stays in reach when there are more than fit at a glance. */
export const foldVariables = (keys: VarKey[], phone: boolean): { shown: VarKey[]; folded: VarKey[] } =>
  keys.length > (phone ? 1 : 2)
    ? { shown: keys.slice(0, 1), folded: keys.slice(1) }
    : { shown: keys, folded: [] }

type Options = Record<VarKey, string[]>

type BarProps = { keys: VarKey[]; disabled?: boolean }

const Clear = () => (
  <Button variant="ghost" icon="x" onClick={clearVariables}>
    Clear
  </Button>
)

const Chips = ({ keys, options, disabled }: BarProps & { options: Options }) => {
  const vars = useUrlVariables()
  const phone = useMedia(PHONE)
  const { shown, folded } = foldVariables(keys, phone)
  const folds = folded.length > 0
  const set = activeCount(vars) > 0
  const chip = (k: VarKey) => (
    <MultiSelect
      key={k}
      label={variableLabel[k]}
      options={options[k]}
      value={vars[k]}
      onChange={(v) => setVariable(k, v)}
      {...(k === 'ref' ? { labels: refLabel } : {})}
    />
  )
  const fields: FilterField[] = folded.map((k) => ({
    key: k,
    label: variableLabel[k],
    options: options[k],
    value: vars[k],
    ...(k === 'ref' ? { labels: refLabel } : {}),
  }))
  return (
    <div className="vars" role="group" aria-label="Filters of the page" inert={disabled === true}>
      {folds && set && !phone ? <Clear /> : null}
      {folds && !phone ? folded.filter((k) => vars[k].length > 0).map(chip) : null}
      {shown.map(chip)}
      {folds ? (
        <Filters
          fields={fields}
          counted={phone}
          onClear={clearVariables}
          onChange={(key, value) => {
            const k = folded.find((f) => f === key)
            if (k) setVariable(k, value)
          }}
        />
      ) : null}
      <SavedViews keys={keys} />
      {!folds && set ? <Clear /> : null}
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
