import { useContext } from 'react'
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
import { shortRepo } from '../lib/repo'
import { Button, Filters, MultiSelect, OrgScope, type FilterField } from '../ui'
import { SavedViews } from './SavedViews'

/** The variable keys of one open repository: every key but the repository itself. */
export const repoVariableKeys: VarKey[] = variableKeys.filter((k) => k !== 'repo')

const filtered: ReadonlySet<RepoTab> = new Set(['runs', 'insights', 'failures', 'logs', 'trends'])

/** Whether a tab of an open repository reads the variables, so its header shows the chips. */
export const readsVariables = (tab: RepoTab): boolean => filtered.has(tab)

const KEYS: Partial<Record<Route['name'], VarKey[]>> = {
  repos: ['repo'],
  prs: ['repo'],
  runs: [...variableKeys],
  failures: ['repo', 'workflow'],
  pick: ['repo', 'workflow'],
  overview: [...variableKeys],
}

const NO_KEYS: VarKey[] = []

/** The variable keys the shell bar offers for a route; an open repository carries its own in its header. */
export const variablesFor = (route: Route): VarKey[] => KEYS[route.name] ?? NO_KEYS

const PHONE = '(max-width: 40rem)'

/** The filters that stand in the row and those behind the Filters button: the first one stays in reach when there are more than fit at a glance. */
export const foldVariables = (keys: VarKey[], phone: boolean): { shown: VarKey[]; folded: VarKey[] } =>
  keys.length > (phone ? 1 : 2)
    ? { shown: keys.slice(0, 1), folded: keys.slice(1) }
    : { shown: keys, folded: [] }

type Options = Record<VarKey, string[]>

type Labels = Partial<Record<VarKey, Readonly<Record<string, string>>>>

const labelsOf = (labels: Labels, key: VarKey) => {
  const own = labels[key]
  return own ? { labels: own } : {}
}

/** What the filter calls each repository: its name alone inside the organization of the reader, like every list. */
export const repoNames = (repos: readonly string[], org: string): Record<string, string> =>
  Object.fromEntries(repos.map((r) => [r, shortRepo(r, org)]))

type BarProps = { keys: VarKey[]; disabled?: boolean }

const Clear = () => (
  <Button variant="ghost" icon="x" onClick={clearVariables}>
    Clear
  </Button>
)

const Chips = ({ keys, options, disabled }: BarProps & { options: Options }) => {
  const vars = useUrlVariables()
  const org = useContext(OrgScope)
  const phone = useMedia(PHONE)
  const { shown, folded } = foldVariables(keys, phone)
  const labels: Labels = { ref: refLabel, repo: repoNames([...options.repo, ...vars.repo], org) }
  const folds = folded.length > 0
  const set = activeCount(vars) > 0
  const chip = (k: VarKey) => (
    <MultiSelect
      key={k}
      label={variableLabel[k]}
      options={options[k]}
      value={vars[k]}
      onChange={(v) => setVariable(k, v)}
      {...labelsOf(labels, k)}
    />
  )
  const fields: FilterField[] = folded.map((k) => ({
    key: k,
    label: variableLabel[k],
    options: options[k],
    value: vars[k],
    ...labelsOf(labels, k),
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
