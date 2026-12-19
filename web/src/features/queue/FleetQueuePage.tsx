import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { Page, Picker, type PickerOption } from '../../ui'
import { Queue } from '../trends/Queue'

const ALL = ''

/** Queue wait and runner saturation across every readable repository; the repository filter starts on All and never opens a repository on its own. */
export const FleetQueuePage = ({ only }: { only?: string }) => {
  const { repos } = useConfig()
  const options = useMemo<PickerOption[]>(
    () => [{ value: ALL, text: 'All repositories' }, ...repos.map((r) => ({ value: r, text: r }))],
    [repos],
  )
  const selected = only ?? ALL
  return (
    <Page
      title="Queue time"
      subtitle="How long jobs wait for a runner and how full each runner pool is, across the repositories this server follows."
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
        <Queue repo={selected} />
      </div>
    </Page>
  )
}
