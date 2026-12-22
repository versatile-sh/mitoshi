import { useState } from 'react'
import { useRunQuery, type RunKey } from '../../api/api'
import { Icon, Menu, MenuItem, Popover, Skeleton } from '../../ui'
import { fillLink, runValues } from '../extensions/read'
import { useExtensionParts } from '../extensions/parts'
import { isLocalRepo } from '../fleet/derive'
import { useUnquarantineMutation } from '../flaky/api'
import { QuarantineDialog, useQuarantining } from '../flaky/Quarantining'
import { quarantineTarget } from '../flaky/quarantine'
import { titleOf } from './derive'
import { useE2eHistoryQuery } from './e2eApi'
import { IssueChoices, type EvidenceState } from './IssueMenu'
import { issueError, sharedPage } from './issueText'
import type { E2EAttempt, E2ETest, JiraProject } from './types'

export type TestMenuProps = {
  run: RunKey
  test: E2ETest
  attempts: readonly E2EAttempt[]
  jira: JiraProject | null
  evidence: EvidenceState
}

type Asked = Pick<TestMenuProps, 'run' | 'test'>

const useTestLinks = ({ run, test }: Asked): { id: string; title: string; to: string }[] => {
  const { links } = useExtensionParts()
  const values = { ...runValues(run), test: titleOf(test), file: test.spec }
  return links
    .filter((l) => l.on.includes('test'))
    .flatMap((l) => {
      const to = fillLink(l.url, values)
      return to ? [{ id: l.id, title: l.title, to }] : []
    })
}

const asideOf = (t: E2ETest) => (t.quarantine && !t.quarantine.expired ? t.quarantine : null)

const broke = (t: E2ETest): boolean => t.outcome === 'failed' || t.outcome === 'flaky'

type ActionsProps = TestMenuProps & { close: () => void; onQuarantine: () => void }

/** What can be done with a test besides reading it: a quarantine, the links of extensions and a new issue, which a repository of this machine has no place for. */
export const TestActions = ({ run, test, attempts, jira, evidence, close, onQuarantine }: ActionsProps) => {
  const may = useQuarantining()
  const [lift, { isLoading }] = useUnquarantineMutation()
  const known = useRunQuery(run).currentData?.run
  const past = useE2eHistoryQuery({ repo: run.repo, test: test.id })
  const extra = useTestLinks({ run, test })
  const aside = asideOf(test)
  const settable = broke(test) || aside !== null
  return (
    <div className="e2e-issue">
      <Menu label="More about this test">
        {settable ? (
          <MenuItem
            icon="flag"
            disabled={!may.allowed || isLoading}
            onSelect={() => {
              close()
              if (aside) void lift({ repo: run.repo, suite: aside.suite, name: aside.name })
              else onQuarantine()
            }}
          >
            {aside ? 'Lift quarantine' : 'Quarantine this test'}
          </MenuItem>
        ) : null}
        {extra.map((l) => (
          <MenuItem key={l.id} href={l.to} onSelect={close}>
            {l.title}
          </MenuItem>
        ))}
      </Menu>
      {settable && !may.allowed ? <p className="e2e-issue-note">{may.reason}</p> : null}
      {!broke(test) || isLocalRepo(run.repo) ? null : evidence === 'waiting' || past.isLoading ? (
        <Skeleton lines={3} />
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
  )
}

/** The menu of an opened test, absent when it has nothing to offer, and the question it asks before a quarantine. */
export const TestMenu = (props: TestMenuProps) => {
  const [asking, setAsking] = useState(false)
  const extra = useTestLinks(props)
  if (!broke(props.test) && !asideOf(props.test) && extra.length === 0) return null
  return (
    <>
      <Popover
        label="More about this test"
        placement="end"
        caret={false}
        triggerClassName="is-quiet"
        trigger={<Icon name="more" size={16} />}
      >
        {(close) => <TestActions {...props} close={close} onQuarantine={() => setAsking(true)} />}
      </Popover>
      {asking ? (
        <QuarantineDialog
          target={quarantineTarget(props.run.repo, props.test)}
          onClose={() => setAsking(false)}
        />
      ) : null}
    </>
  )
}
