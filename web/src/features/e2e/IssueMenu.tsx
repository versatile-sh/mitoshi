import { useRunQuery, type RunKey } from '../../api/api'
import { useClipboard } from '../../lib/clipboard'
import { Icon, Menu, MenuItem, Popover, Skeleton } from '../../ui'
import { isLocalRepo } from '../fleet/derive'
import { useE2eHistoryQuery } from './e2eApi'
import { githubIssue, issueError, issueMarkdown, jiraIssue, sharedPage, type IssueFacts } from './issueText'
import type { E2EAttempt, E2ETest, JiraProject } from './types'

/** Whether the error of a test is here: `closed` to a reader without the export permission, `unread` when the server could not give it. */
export type EvidenceState = 'read' | 'waiting' | 'closed' | 'unread'

const without: Record<EvidenceState, string> = {
  read: '',
  waiting: '',
  closed: ' The text leaves out the error, which needs the export permission.',
  unread: ' The text leaves out the error, which could not be read.',
}

type ChoicesProps = {
  facts: IssueFacts
  jira: JiraProject | null
  evidence: EvidenceState
  close: () => void
}

/** The places a new issue about a test can be opened in, as links that carry its text. */
export const IssueChoices = ({ facts, jira, evidence, close }: ChoicesProps) => {
  const [copied, copy] = useClipboard()
  return (
    <>
      <p className="e2e-issue-note">
        Opens a form with the text filled in. Nothing is sent until you submit it.{without[evidence]}
      </p>
      <Menu label="New issue about this test">
        <MenuItem icon="plus" href={githubIssue(facts)} onSelect={close}>
          New issue on GitHub
        </MenuItem>
        {jira ? (
          <MenuItem icon="plus" href={jiraIssue(facts, jira)} onSelect={close}>
            New issue in Jira
          </MenuItem>
        ) : null}
        <MenuItem icon={copied ? 'check' : 'copy'} onSelect={() => void copy(issueMarkdown(facts))}>
          {copied ? 'Copied' : 'Copy the text'}
        </MenuItem>
      </Menu>
    </>
  )
}

export type IssueMenuProps = {
  run: RunKey
  test: E2ETest
  attempts: readonly E2EAttempt[]
  jira: JiraProject | null
  evidence: EvidenceState
}

/** The action of a failed test that opens a new issue in the session of the reader, who sends it; a repository of this machine has no place for one. */
export const IssueMenu = ({ run, test, attempts, jira, evidence }: IssueMenuProps) => {
  const known = useRunQuery(run).currentData?.run
  const past = useE2eHistoryQuery({ repo: run.repo, test: test.id })
  if (isLocalRepo(run.repo)) return null
  return (
    <Popover
      label="New issue about this test"
      triggerName={null}
      trigger={
        <>
          <Icon name="plus" />
          New issue
        </>
      }
    >
      {(close) => (
        <div className="e2e-issue">
          {evidence === 'waiting' || past.isLoading ? (
            <Skeleton lines={4} />
          ) : (
            <IssueChoices
              facts={{
                run: known ?? run,
                test,
                error: issueError(attempts),
                history: past.currentData,
                page: sharedPage(run, test.id, location),
              }}
              jira={jira}
              evidence={evidence}
              close={close}
            />
          )}
        </div>
      )}
    </Popover>
  )
}
