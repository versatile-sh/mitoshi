import { useState } from 'react'
import {
  Badge,
  Banner,
  Button,
  Cell,
  ErrorState,
  Note,
  Segmented,
  SelectField,
  Table,
  TextField,
} from '../../ui'
import { useEraseMutation } from './api'
import {
  canErase,
  identityKind,
  sameTarget,
  scopes,
  targetReady,
  type ErasureReport,
  type ErasureScope,
  type ErasureTarget,
} from './erasure'

const labels: Record<ErasureScope, { field: string; placeholder: string; hint: string }> = {
  user: {
    field: 'Identity',
    placeholder: 'octocat',
    hint: 'Sessions, identity links, assistant conversations and personal settings are deleted. Audit rows keep a pseudonym so the log stays verifiable.',
  },
  repo: {
    field: 'Repository',
    placeholder: 'acme/web',
    hint: 'Runs, jobs, samples, logs, analyses, flaky and quarantine state and the log objects only this repository uses are deleted.',
  },
  org: {
    field: 'Organisation',
    placeholder: 'acme',
    hint: 'Everything of the organisation is deleted, then its settings. The audit log of the organisation stays as the record of what happened.',
  },
}

const Counts = ({ report }: { report: ErasureReport }) => (
  <Table>
    <thead>
      <tr>
        <th scope="col">{report.dryRun ? 'Would be erased' : 'Erased'}</th>
        <th scope="col">Rows</th>
      </tr>
    </thead>
    <tbody>
      {report.tables.map((t) => (
        <tr key={t.table}>
          <td className="mono">{t.table}</td>
          <td className="mono">{t.rows}</td>
        </tr>
      ))}
      <tr>
        <td className="mono">blob objects</td>
        <td className="mono">{report.blobs}</td>
      </tr>
    </tbody>
  </Table>
)

/** An admin purge of a person, a repository or an organisation: a dry run first, then a typed confirmation; every real run is audited with counts only. */
export const ErasureCell = () => {
  const [target, setTarget] = useState<ErasureTarget>({ scope: 'repo', kind: 'login', value: '' })
  const [preview, setPreview] = useState<{ for: ErasureTarget; report: ErasureReport } | null>(null)
  const [done, setDone] = useState<ErasureReport | null>(null)
  const [typed, setTyped] = useState('')
  const [erase, { isLoading, isError, error, reset }] = useEraseMutation()
  const edit = (patch: Partial<ErasureTarget>) => {
    setTarget({ ...target, ...patch })
    setPreview(null)
    setDone(null)
    setTyped('')
    reset()
  }
  const current = preview && sameTarget(preview.for, target) ? preview.report : null
  const ask = () => {
    setDone(null)
    void erase({ target, dryRun: true, confirm: '' })
      .unwrap()
      .then(
        (report) => report && setPreview({ for: target, report }),
        () => undefined,
      )
  }
  const run = () => {
    if (!current) return
    void erase({ target, dryRun: false, confirm: typed })
      .unwrap()
      .then(
        (report) => {
          setDone(report)
          setPreview(null)
          setTyped('')
        },
        () => undefined,
      )
  }
  const text = labels[target.scope]
  return (
    <Cell
      id="access-erasure"
      title="Erase data"
      info="Permanent. Every erasure is recorded in the audit log with who, what scope and how many rows; never the erased content."
      span="full"
    >
      <form
        className="ac-form"
        onSubmit={(e) => {
          e.preventDefault()
          ask()
        }}
      >
        <Segmented
          label="What to erase"
          value={target.scope}
          options={scopes}
          onChange={(scope) => edit({ scope, value: '' })}
        />
        {target.scope === 'user' ? (
          <SelectField
            label="Identify by"
            value={target.kind}
            options={[
              { value: 'login', label: 'GitHub login' },
              { value: 'sub', label: 'Identity provider subject' },
            ]}
            onChange={(kind) => edit({ kind: identityKind(kind) })}
          />
        ) : null}
        <TextField
          label={text.field}
          value={target.value}
          onChange={(value) => edit({ value })}
          placeholder={text.placeholder}
          hint={text.hint}
        />
        <Button type="submit" variant="primary" icon="search" disabled={!targetReady(target) || isLoading}>
          Preview
        </Button>
      </form>
      {current ? (
        <div className="ac-result">
          <Banner tone="danger">
            This cannot be undone. Nothing has been erased yet; these are the counts a real run would remove.
          </Banner>
          <Counts report={current} />
          {current.notes.map((n) => (
            <Note key={n}>{n}</Note>
          ))}
          <form
            className="ac-form"
            onSubmit={(e) => {
              e.preventDefault()
              run()
            }}
          >
            <TextField
              label={`Type ${current.confirm} to confirm`}
              value={typed}
              onChange={setTyped}
              autoComplete="off"
              mono
            />
            <Button
              type="submit"
              variant="primary"
              icon="x-circle"
              disabled={!canErase(current, typed) || isLoading}
            >
              Erase permanently
            </Button>
          </form>
        </div>
      ) : null}
      {done ? (
        <div className="ac-result">
          <p>
            <Badge tone="ok">done</Badge> <span className="mono">{done.target}</span> was erased: {done.total}{' '}
            rows and objects. Repeating the request is safe.
          </p>
          <Counts report={done} />
          {done.notes.map((n) => (
            <Note key={n}>{n}</Note>
          ))}
        </div>
      ) : null}
      {isError ? <ErrorState error={error} /> : null}
    </Cell>
  )
}
