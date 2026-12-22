import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { Picker, type PickerOption } from '../../ui'

const ALL = ''
const NONE: string[] = []

/** The control that narrows a page to one repository; it starts on all of them and never picks one by itself. */
export const RepoFilter = ({
  only,
  known = NONE,
  all = 'All repositories',
  onSelect,
}: {
  only: string | undefined
  known?: string[]
  all?: string
  onSelect: (repo: string | undefined) => void
}) => {
  const { repos } = useConfig()
  const options = useMemo<PickerOption[]>(
    () => [
      { value: ALL, text: all },
      ...[...new Set([...repos, ...known])].map((r) => ({ value: r, text: r })),
    ],
    [repos, known, all],
  )
  return (
    <Picker
      label="Repository filter"
      trigger={<span>{only ?? all}</span>}
      options={options}
      value={only ?? ALL}
      searchable
      onSelect={(v) => onSelect(v === ALL ? undefined : v)}
    />
  )
}
