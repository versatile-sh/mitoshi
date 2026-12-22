import { useMemo } from 'react'
import { Picker, type PickerOption } from '../../ui'
import { useOverview } from '../overview/api'

const SEARCH_FROM = 8

type ChipPickerProps = {
  label: string
  value: string
  options: PickerOption[]
  all: string
  onSelect: (value: string) => void
}

/** A button that says what a page is narrowed to, `Branch main`, and opens the choices; `all` is the one that narrows nothing. */
export const ChipPicker = ({ label, value, options, all, onSelect }: ChipPickerProps) => (
  <Picker
    label={label}
    triggerClassName={value ? 'chip-btn is-set' : 'chip-btn'}
    trigger={
      <>
        <span className="chip-key">{label}</span>
        <span className="chip-value">{options.find((o) => o.value === value)?.text ?? (value || 'All')}</span>
      </>
    }
    options={[{ value: '', text: all }, ...options]}
    value={value}
    searchable={options.length >= SEARCH_FROM}
    onSelect={onSelect}
  />
)

/** The followed repositories by name; `none` once it is known that there is not one. */
export const useFollowedRepos = (): { repos: string[]; none: boolean } => {
  const { data } = useOverview()
  const repos = useMemo(() => (data?.repos ?? []).map((r) => r.repo).toSorted(), [data])
  return { repos, none: data !== undefined && repos.length === 0 }
}

/** The repository a page of the tests is narrowed to, on the same place in each of them. */
export const RepoChip = ({
  repos,
  value,
  onSelect,
}: {
  repos: readonly string[]
  value: string
  onSelect: (repo: string) => void
}) => (
  <ChipPicker
    label="Repository"
    all="All repositories"
    value={value}
    options={repos.map((r) => ({ value: r, text: r }))}
    onSelect={onSelect}
  />
)
