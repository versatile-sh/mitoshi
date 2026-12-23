import { useState } from 'react'
import { plural } from '../../lib/format'
import { toProblem } from '../../lib/problem'
import { Input, Segmented } from '../../ui'
import { InlineForm } from '../settings/InlineForm'
import { OpenRow } from '../settings/OpenRow'
import { Fact, Setting } from '../settings/Setting'
import { Group, useLocked } from '../settings/Sheet'
import { useEraseMutation } from './api'
import {
  canErase,
  scopes,
  targetReady,
  type ErasureReport,
  type ErasureScope,
  type ErasureTarget,
  type IdentityKind,
} from './erasure'

type ScopeText = { box: string; example: string; goes: string; stays: string }

const scopeText: Record<ErasureScope, ScopeText> = {
  user: {
    box: 'Who',
    example: 'octocat',
    goes: 'The sessions, linked accounts, assistant conversations and personal settings go.',
    stays: 'The audit log keeps a made-up name in place of theirs, so that it can still be checked.',
  },
  repo: {
    box: 'Repository',
    example: 'acme/web',
    goes: 'Its runs, jobs, samples, logs, diagnosis and flaky tests go.',
    stays: 'While this server follows it, the next read of GitHub brings the recent runs back.',
  },
  org: {
    box: 'Organization',
    example: 'acme',
    goes: 'Everything of its repositories goes, and then its settings.',
    stays: 'Its audit log stays, as the record of what happened.',
  },
}

const identities: { value: IdentityKind; label: string }[] = [
  { value: 'login', label: 'GitHub login' },
  { value: 'sub', label: 'Id at the provider' },
]

const Counts = ({ report }: { report: ErasureReport }) => (
  <>
    {report.total === 0 ? 'Nothing is kept about it.' : `${plural(report.total, 'thing')} in all.`}
    {report.total > 0 ? (
      <ul className="st-lines ac-counts">
        {[...report.tables, { table: 'log files', rows: report.blobs }]
          .filter((t) => t.rows > 0)
          .map((t) => (
            <li key={t.table}>
              <span>{t.table.replaceAll('_', ' ')}</span> <span className="ac-count">{t.rows}</span>
            </li>
          ))}
      </ul>
    ) : null}
    {report.notes.map((n) => (
      <p key={n} className="st-fact-note">
        {n}
      </p>
    ))}
  </>
)

type Step = { at: 'ask' } | { at: 'sure'; report: ErasureReport } | { at: 'done'; report: ErasureReport }

const start: ErasureTarget = { scope: 'user', kind: 'login', value: '' }

const Sure = ({
  report,
  busy,
  problem,
  onErase,
  onBack,
}: {
  report: ErasureReport
  busy: boolean
  problem: string
  onErase: (typed: string) => void
  onBack: () => void
}) => {
  const [typed, setTyped] = useState('')
  return (
    <>
      <Fact label="What would go" help="Nothing is erased yet.">
        <Counts report={report} />
      </Fact>
      <InlineForm
        label={`Erase ${report.target}`}
        submitLabel="Erase for good"
        busyLabel="Erasing"
        busy={busy}
        missing={canErase(report, typed) ? '' : `Type ${report.confirm} to go on.`}
        problem={problem}
        onSubmit={() => onErase(typed)}
        onCancel={onBack}
      >
        <Setting
          id="erase-sure"
          label="Are you sure?"
          help={
            <>
              This cannot be undone. Type <span className="mono">{report.confirm}</span>.
            </>
          }
          htmlFor="erase-sure-box"
        >
          <Input
            mono
            id="erase-sure-box"
            value={typed}
            autoComplete="off"
            onChange={(e) => setTyped(e.target.value)}
          />
        </Setting>
      </InlineForm>
    </>
  )
}

/** Erases a person, a repository or an organization for good: it counts first what would go, and then asks for the name. */
export const Erase = () => {
  const [open, setOpen] = useState(false)
  const [target, setTarget] = useState(start)
  const [step, setStep] = useState<Step>({ at: 'ask' })
  const [erase, erasing] = useEraseMutation()
  const locked = useLocked()
  const text = scopeText[target.scope]
  const problem = erasing.error ? toProblem(erasing.error).detail || toProblem(erasing.error).title : ''
  const change = (patch: Partial<ErasureTarget>) => {
    setTarget({ ...target, ...patch })
    erasing.reset()
  }
  const back = () => {
    erasing.reset()
    setStep({ at: 'ask' })
  }
  const run = async (dryRun: boolean, confirm: string) => {
    const { data } = await erase({ target, dryRun, confirm })
    if (data) setStep({ at: dryRun ? 'sure' : 'done', report: data })
  }
  return (
    <Group title="Erase">
      <OpenRow
        id="erase"
        label="Erase a person, a repository or an organization"
        help="For good. The audit log keeps who did it and how many things went, never what they were."
        open={open}
        onToggle={() => setOpen((was) => !was)}
      >
        {step.at === 'ask' ? (
          <InlineForm
            label="Count what would be erased"
            submitLabel="Count what would go"
            busyLabel="Counting"
            busy={erasing.isLoading}
            missing={locked || (targetReady(target) ? '' : `Write the name, as in ${text.example}.`)}
            problem={problem}
            onSubmit={() => void run(true, '')}
            onCancel={() => setOpen(false)}
          >
            <Setting id="erase-what" label="What to erase" help={`${text.goes} ${text.stays}`}>
              <Segmented
                label="What to erase"
                value={target.scope}
                options={scopes}
                onChange={(scope) => change({ scope, value: '' })}
              />
            </Setting>
            {target.scope === 'user' ? (
              <Setting id="erase-by" label="Known by">
                <Segmented
                  label="Known by"
                  value={target.kind}
                  options={identities}
                  onChange={(kind) => change({ kind })}
                />
              </Setting>
            ) : null}
            <Setting id="erase-name" label={text.box} htmlFor="erase-name-box">
              <Input
                mono
                id="erase-name-box"
                value={target.value}
                placeholder={target.scope === 'user' && target.kind === 'sub' ? '00u8c1' : text.example}
                autoComplete="off"
                onChange={(e) => change({ value: e.target.value })}
              />
            </Setting>
          </InlineForm>
        ) : step.at === 'sure' ? (
          <Sure
            report={step.report}
            busy={erasing.isLoading}
            problem={problem}
            onErase={(typed) => void run(false, typed)}
            onBack={back}
          />
        ) : (
          <Fact label={<span className="mono">{step.report.target}</span>} help="It is erased.">
            <Counts report={step.report} />
          </Fact>
        )}
      </OpenRow>
    </Group>
  )
}
