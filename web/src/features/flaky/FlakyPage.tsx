import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { Page } from '../../ui'
import { RepoChip, useFollowedRepos } from '../e2e/ChipPicker'
import { NoFollowedRepos } from '../onboarding/empty'
import { FlakySection } from './FlakySection'

const ALL = ''

/** Flaky tests of the whole organization, or of the one repository picked here; it never opens a repository by itself. */
export const FlakyPage = ({ repo = ALL }: { repo?: string }) => {
  const { repos, none } = useFollowedRepos()
  if (none)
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
        <RepoChip
          repos={repos}
          value={repo}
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
