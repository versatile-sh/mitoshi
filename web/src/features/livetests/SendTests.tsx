import { useState } from 'react'
import { useConfig } from '../../app/config'
import { href } from '../../app/route'
import { Button, CodeBlock, LinkButton } from '../../ui'
import { openHelp } from '../help/helpStore'
import { sendTestsSteps } from '../onboarding/snippets'
import { StackPicker } from '../onboarding/StackCommands'
import { noteOf, STACKS, stackOf } from '../onboarding/stacks'
import './live.css'

const ONE_FILE = STACKS.filter((s) => s.file)
const SAMPLE_SERVER = 'https://mitoshi.example.com'

/** The two things that a workflow does to send the time of each test: its tests write their results to a file, and a step sends that file to this server. */
export const SendSteps = () => {
  const { mode } = useConfig()
  const [id, setId] = useState<string>('go')
  const stack = stackOf(id)
  const note = noteOf(stack.id)
  return (
    <ol className="st-steps">
      <li>
        <div className="st-step">
          <h3>Write the results of the tests to a file</h3>
          <StackPicker stacks={ONE_FILE} value={stack.id} onSelect={setId} />
        </div>
        <CodeBlock code={stack.record} label={`${stack.label} test command`} />
        {note ? <p className="muted">{note}</p> : null}
      </li>
      <li>
        <h3>Send that file to this server</h3>
        <CodeBlock
          code={sendTestsSteps(
            mode === 'demo' ? SAMPLE_SERVER : location.origin,
            stack.file ?? '',
            stack.format,
          )}
          label="workflow steps"
        />
        <p className="muted">
          The first step goes before the tests, the last one ends the job. With the permission{' '}
          <code>id-token</code> a run signs in here without a secret.
        </p>
      </li>
    </ol>
  )
}

const SHOWS = 'This page shows which tests take longest, vary most, got slower or fail.'

/** The speed of the tests before a run sent the time of one: the two steps to get it, or for a dashboard on the computer of the reader why it has none and where to look instead. */
export const NoTimes = ({ repo }: { repo: string }) => {
  const local = useConfig().mode === 'local'
  return (
    <div className="st">
      <h2>No test times yet</h2>
      <p className="muted">
        {local
          ? `${SHOWS} The runs send these times to a Mitoshi server while they run. This dashboard is on your own computer, which the machines of GitHub cannot reach. The reports of the runs have times too.`
          : `${SHOWS} A run sends the time of each test while they run, once its workflow does two things.`}
      </p>
      {local ? null : <SendSteps />}
      <div className="st-more">
        {local ? (
          <LinkButton href={href({ name: 'e2e', ...(repo ? { only: repo } : {}), tab: 'slowest' })}>
            Slowest tests in the reports
          </LinkButton>
        ) : null}
        <Button
          onClick={() =>
            openHelp(
              local
                ? { view: 'guide', guide: '20-quick-start-team' }
                : { view: 'guide', guide: '04-sampler-action', anchor: 'test-progress' },
            )
          }
        >
          {local ? 'Set up a server' : 'How this works'}
        </Button>
      </div>
    </div>
  )
}
