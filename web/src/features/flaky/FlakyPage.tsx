import { useMemo } from 'react'
import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { Page, SelectField } from '../../ui'
import { NoFollowedRepos } from '../onboarding/empty'
import { useOverview } from '../overview/api'
import { FlakySection } from './FlakySection'

const ALL = ''

/** Flaky tests of the whole organization, or of the one repository picked here; it never opens a repository by itself. */
export const FlakyPage = ({ repo = ALL }: { repo?: string }) => {
  const { data } = useOverview()
  const repos = useMemo(() => (data?.repos ?? []).map((r) => r.repo).toSorted(), [data])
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
        <SelectField
          label="Repository"
          value={repo}
          options={[{ value: ALL, label: 'All repositories' }, ...repos.map((r) => ({ value: r, label: r }))]}
          onChange={(v) => {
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
