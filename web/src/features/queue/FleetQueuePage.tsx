import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { Page, Picker, type PickerOption } from '../../ui'
import { Queue } from '../trends/Queue'
import { useFleetRuns } from '../fleet/api'

const ALL = ''

/** Fleet queue wait with an optional repository filter. */
export const FleetQueuePage = ({ only }: { only?: string }) => {
  const { repos } = useConfig()
  const options = useMemo<PickerOption[]>(
    () => [{ value: ALL, text: 'All repositories' }, ...repos.map((r) => ({ value: r, text: r }))],
    [repos],
  )
  const selected = only ?? ALL
  const { runs: all } = useFleetRuns()
  const runs = useMemo(() => (selected ? all.filter((run) => run.repo === selected) : all), [all, selected])
  return (
    <Page
      title="Queue time"
      subtitle="Runner wait times and peak demand by pool."
      width="wide"
      actions={
        <Picker
          label="Repository filter"
          trigger={<span>{selected === ALL ? 'All repositories' : selected}</span>}
          options={options}
          value={selected}
          searchable
          onSelect={(v) => go(href(v === ALL ? { name: 'queue' } : { name: 'queue', only: v }))}
        />
      }
    >
      <div className="page-body">
        <Queue repo={selected} runs={runs} />
      </div>
    </Page>
  )
}
