import { useClipboard } from '../../lib/clipboard'
import { Menu, MenuItem } from '../../ui'
import { githubIssue, issueMarkdown, jiraIssue, type IssueFacts } from './issueText'
import type { JiraProject } from './types'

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
    <div className="e2e-issue-new">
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
    </div>
  )
}
