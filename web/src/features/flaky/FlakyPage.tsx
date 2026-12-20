import { useMemo } from 'react'
import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { Page, Picker, type PickerOption } from '../../ui'
import { NoFollowedRepos } from '../onboarding/empty'
import { useOverview } from '../overview/api'
import { FlakySection } from './FlakySection'

const ALL = ''

/** Flaky tests of the whole organization, or of the one repository picked here; it never opens a repository by itself. */
export const FlakyPage = ({ repo = ALL }: { repo?: string }) => {
  const { data } = useOverview()
  const repos = useMemo(() => (data?.repos ?? []).map((r) => r.repo).toSorted(), [data])
  const options = useMemo<PickerOption[]>(
    () => [{ value: ALL, text: 'All repositories' }, ...repos.map((r) => ({ value: r, text: r }))],
    [repos],
  )
  if (data !== undefined && repos.length === 0)
    return (
      <Page title="Flaky tests" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="Flaky tests"
      subtitle="Tests that failed and passed on the same commit across the followed repositories, with their history and quarantine."
      width="wide"
      actions={
        <Picker
          label="Repository"
          triggerClassName={repo ? 'chip-btn is-set' : 'chip-btn'}
          trigger={
            <>
              <span className="chip-key">Repository</span>
              <span className="chip-value">{repo || 'All'}</span>
            </>
          }
          options={options}
          value={repo}
          searchable
          onSelect={(v) => {
            go(href({ name: 'flaky', ...(v ? { repo: v } : {}) }))
          }}
        />
      }
    >
      <div className="page-body">
        <FlakySection repo={repo} />
      </div>
    </Page>
  )
}
