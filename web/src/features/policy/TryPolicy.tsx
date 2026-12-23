import { useState } from 'react'
import { toProblem } from '../../lib/problem'
import { Badge, Input } from '../../ui'
import { actionText, roleName, ruleText } from '../access/words'
import { Choice } from '../settings/Choice'
import { InlineForm } from '../settings/InlineForm'
import { OpenRow } from '../settings/OpenRow'
import { Fact, Setting } from '../settings/Setting'
import { showAnswer } from '../settings/settingAnchor'
import { useLocked } from '../settings/Sheet'
import { usePolicyCheckMutation } from './api'
import { checkBody, checkMissing, policyActions, type CheckInput, type CheckResult } from './governance'

const start: CheckInput = {
  login: '',
  email: '',
  groups: '',
  action: 'read_runs',
  repo: '',
  topics: '',
  visibility: 'private',
}

const visibilities = [
  { value: 'private', text: 'Private' },
  { value: 'internal', text: 'Internal' },
  { value: 'public', text: 'Public' },
]

type Box = {
  key: 'login' | 'email' | 'groups' | 'repo' | 'topics'
  label: string
  help?: string
  example: string
}

const who: readonly Box[] = [
  { key: 'login', label: 'GitHub login', example: 'octocat' },
  { key: 'email', label: 'Email', example: 'ana@acme.com' },
  { key: 'groups', label: 'Groups', help: 'With commas between them.', example: 'platform, testers' },
]

const where: readonly Box[] = [
  { key: 'repo', label: 'Repository', example: 'acme/web' },
  { key: 'topics', label: 'Its topics', help: 'With commas between them.', example: 'public-ci' },
]

/** What the policy answered: allowed or refused, by which rule, and the roles that the groups gave. */
export const Answer = ({ result }: { result: CheckResult }) => (
  <Fact
    label="Answer"
    note={
      result.roles.length > 0
        ? `The groups give the role ${result.roles.map(roleName).join(', ')}.`
        : 'The groups give no role.'
    }
  >
    <span className="po-answer">
      <Badge tone={result.allow ? 'neutral' : 'danger'}>{result.allow ? 'Allowed' : 'Refused'}</Badge>
      <span>{ruleText(result.rule, result.reason)}</span>
    </span>
  </Fact>
)

/** Asks the policy about a person and a repository that may be made up; the answer stands under the form. */
export const TryPolicy = () => {
  const [open, setOpen] = useState(false)
  const [input, setInput] = useState(start)
  const [check, { data, isLoading, error, reset }] = usePolicyCheckMutation()
  const locked = useLocked()
  const problem = error ? toProblem(error) : null
  const set = (patch: Partial<CheckInput>) => {
    reset()
    setInput((i) => ({ ...i, ...patch }))
  }
  const field = (b: Box) => (
    <Setting
      key={b.key}
      id={`try-${b.key}`}
      label={b.label}
      {...(b.help ? { help: b.help } : {})}
      htmlFor={`try-${b.key}-box`}
    >
      <Input
        id={`try-${b.key}-box`}
        value={input[b.key]}
        placeholder={b.example}
        autoComplete="off"
        onChange={(e) => set({ [b.key]: e.target.value })}
      />
    </Setting>
  )
  return (
    <OpenRow
      id="dry-run"
      label="Ask the policy"
      help="See what it answers for a person and a repository, also made up ones. Nothing is changed by it."
      open={open}
      onToggle={() => setOpen((was) => !was)}
    >
      <InlineForm
        label="Ask the policy"
        submitLabel="Ask"
        busyLabel="Asking"
        busy={isLoading}
        missing={locked || checkMissing(input)}
        problem={problem ? problem.detail || problem.title : ''}
        onSubmit={() => void check(checkBody(input))}
        onCancel={() => setOpen(false)}
      >
        {who.map(field)}
        <Setting id="try-action" label="Wants to">
          <Choice
            label="Wants to"
            value={input.action}
            options={policyActions.map((a) => ({ value: a, text: actionText(a) }))}
            onSelect={(action) => set({ action })}
          />
        </Setting>
        {where.map(field)}
        <Setting id="try-visibility" label="Its visibility">
          <Choice
            label="Its visibility"
            value={input.visibility}
            options={visibilities}
            onSelect={(visibility) => set({ visibility })}
          />
        </Setting>
      </InlineForm>
      {data ? (
        <div role="status" className="st-answer" ref={showAnswer}>
          <Answer result={data} />
        </div>
      ) : null}
    </OpenRow>
  )
}
