import type { Ref } from 'react'
import { Combobox } from '../ui'

export type RepoSwitcherProps = {
  repo: string
  repos: string[]
  onSelect: (repo: string) => void
  inputRef: Ref<HTMLInputElement>
}

export const RepoSwitcher = ({ repo, repos, onSelect, inputRef }: RepoSwitcherProps) => (
  <Combobox
    label="Switch repository"
    placeholder={repo || 'Switch repository'}
    options={repos.map((r) => ({ value: r, label: r }))}
    onSelect={onSelect}
    inputRef={inputRef}
    hint="/"
    emptyText="No followed repository matches"
  />
)
