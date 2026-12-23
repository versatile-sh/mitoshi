import { useContext, useState } from 'react'
import { useRunsQuery } from '../api/api'
import { showsOne } from '../app/narrow'
import { followed } from '../app/pageFilters'
import { useRouteFact } from '../app/route'
import { replaceSearch } from '../app/urlState'
import { setVariable, useUrlVariables, variableLabel, type VarKey, writeVariable } from '../app/variables'
import { useRepoList, useRunsFilters } from '../features/fleet/api'
import { facets } from '../features/fleet/derive'
import type { Facets } from '../features/fleet/types'
import { useMedia } from '../lib/media'
import { refClasses, refLabel } from '../lib/refClass'
import { shortRepo } from '../lib/repo'
import { Button, Filters, MultiSelect, OrgScope, Tooltip, type Asked, type FilterField } from '../ui'
import { SavedViews } from './SavedViews'

const PHONE = '(max-width: 40rem)'

const BESIDE_VIEWS = '(width < 90rem)'

/** The filters that stand in the row and those behind the Filters button: the first one stays in reach when there are more than fit at a glance. */
export const foldVariables = (
  keys: readonly VarKey[],
  phone: boolean,
): { shown: readonly VarKey[]; folded: readonly VarKey[] } =>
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

/** The options of each filter: the followed repositories, and what is held by the runs that the reader looks at. */
export const optionsOf = (repos: string[], held: Facets): Options => ({
  repo: repos.toSorted(),
  ...held,
  ref: [...refClasses],
})

type BarProps = { keys: readonly VarKey[]; disabled?: boolean }

const Clear = ({ onClear }: { onClear: () => void }) => (
  <Tooltip title="Clear" placement="below" whenCut>
    {(bind) => (
      <Button {...bind} variant="ghost" icon="x" onClick={onClear}>
        Clear
      </Button>
    )}
  </Tooltip>
)

/** Options that the server has: how many there are of each filter, whether they are on their way, and who is told that a filter opens or is about to. */
type FromServer = Required<Pick<Asked, 'looking' | 'onAsk'>> & {
  total: Record<keyof Facets, number>
  onNear: () => void
}

const hasServer = (key: VarKey): key is keyof Facets => key !== 'repo' && key !== 'ref'

const totalOf = (from: FromServer | undefined, key: VarKey): Pick<Asked, 'total'> =>
  from && hasServer(key) ? { total: from.total[key] } : {}

const askedOf = (from: FromServer | undefined, key: VarKey): Asked =>
  from && hasServer(key) ? { ...totalOf(from, key), looking: from.looking, onAsk: from.onAsk } : {}

const Chips = ({ keys, options, disabled, from }: BarProps & { options: Options; from?: FromServer }) => {
  const vars = useUrlVariables()
  const org = useContext(OrgScope)
  const phone = useMedia(PHONE)
  const single = useRouteFact(showsOne)
  const counted = useMedia(single ? BESIDE_VIEWS : PHONE)
  const { shown, folded } = foldVariables(keys, phone)
  const labels: Labels = { ref: refLabel, repo: repoNames([...options.repo, ...vars.repo], org) }
  const folds = folded.length > 0
  const fieldOf = (k: VarKey): FilterField => ({
    key: k,
    label: variableLabel[k],
    options: options[k],
    value: followed(vars[k], single),
    single,
    ...totalOf(from, k),
    ...labelsOf(labels, k),
  })
  const chip = (k: VarKey) => {
    const { key, ...field } = fieldOf(k)
    return <MultiSelect key={key} {...field} {...askedOf(from, k)} onChange={(v) => setVariable(k, v)} />
  }
  const isSet = (k: VarKey): boolean => fieldOf(k).value.length > 0
  const set = keys.some(isSet)
  const unfolded = counted ? [] : folded.filter(isSet)
  const clear = (): void =>
    replaceSearch((q) => {
      for (const k of keys) writeVariable(q, k, [])
    })
  return (
    <div
      className={unfolded.length > 0 ? 'vars has-folded' : 'vars'}
      role="group"
      aria-label="Filters of the page"
      inert={disabled === true}
      onPointerOver={from?.onNear}
      onFocus={from?.onNear}
      onTouchStart={from?.onNear}
    >
      {set && !phone ? <Clear onClear={clear} /> : null}
      {unfolded.map(chip)}
      {shown.map(chip)}
      {folds ? (
        <Filters
          fields={folded.map(fieldOf)}
          counted={counted}
          looking={from?.looking ?? false}
          onAsk={from?.onAsk}
          onClear={clear}
          onChange={(key, value) => {
            const k = folded.find((f) => f === key)
            if (k) setVariable(k, value)
          }}
        />
      ) : null}
      <SavedViews keys={keys} />
      {set && phone && !folds ? <Clear onClear={clear} /> : null}
    </div>
  )
}

const withPicked = (options: string[], picked: string[], total: number): string[] =>
  options.length < total ? [...picked.filter((v) => !options.includes(v)), ...options] : options

const FleetBar = ({ keys }: BarProps) => {
  const vars = useUrlVariables()
  const single = useRouteFact(showsOne)
  const repos = useRepoList()
  const [typed, setTyped] = useState<string | null>(null)
  const { options, total, isLooking, prepare } = useRunsFilters(typed, followed(vars.repo, single))
  const listed: Facets = {
    workflow: withPicked(options.workflow, vars.workflow, total.workflow),
    branch: withPicked(options.branch, vars.branch, total.branch),
    event: withPicked(options.event, vars.event, total.event),
    actor: withPicked(options.actor, vars.actor, total.actor),
  }
  return (
    <Chips
      keys={keys}
      options={optionsOf(repos, listed)}
      from={{ total, looking: isLooking, onAsk: setTyped, onNear: prepare }}
    />
  )
}

const ReposBar = ({ keys }: BarProps) => <Chips keys={keys} options={optionsOf(useRepoList(), facets([]))} />

const RepoBar = ({ keys, repo, disabled }: BarProps & { repo: string }) => {
  const { currentData } = useRunsQuery({ repo }, { skip: disabled === true })
  return (
    <Chips keys={keys} disabled={disabled === true} options={optionsOf([repo], facets(currentData ?? []))} />
  )
}

const reposAlone = (keys: readonly VarKey[]): boolean => keys.every((k) => k === 'repo')

/** Variable chips, or nothing when there are no keys; with a repository the options come from that repository only, and `disabled` makes the chips inert and stops their query. What the runs of the fleet hold is asked for once the reader reaches for the filters. */
export const VariablesBar = ({ keys, repo, disabled }: BarProps & { repo?: string }) =>
  keys.length === 0 ? null : repo ? (
    <RepoBar keys={keys} repo={repo} disabled={disabled === true} />
  ) : reposAlone(keys) ? (
    <ReposBar keys={keys} />
  ) : (
    <FleetBar keys={keys} />
  )
