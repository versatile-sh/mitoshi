import { useState } from 'react'
import {
  Badge,
  Button,
  Cell,
  ChipList,
  ErrorState,
  Note,
  SelectField,
  Switch,
  Table,
  TextField,
} from '../../ui'
import { useSaveBindingsMutation } from './api'
import { mayOpen, openingProblem } from './opening'
import { bindingKinds } from './read'
import type { Access, BindingKind, BindingRow } from './types'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const kindLabel: Record<BindingKind, string> = {
  group: 'IdP group',
  github_team: 'GitHub team',
  github_org: 'GitHub organization',
  email_domain: 'Verified email domain',
}

const kindHint: Record<BindingKind, string> = {
  group: 'platform',
  github_team: 'acme/platform',
  github_org: 'acme',
  email_domain: 'acme.com',
}

const splitGlobs = (v: string): string[] =>
  v
    .split(',')
    .map((g) => g.trim())
    .filter(Boolean)

const same = (a: BindingRow[], b: BindingRow[]): boolean => JSON.stringify(a) === JSON.stringify(b)

type DraftProps = { access: Access; draft: BindingRow[]; onChange: (next: BindingRow[]) => void }

const BindingsTable = ({ access, draft, onChange }: DraftProps) =>
  draft.length === 0 ? (
    <GuidedEmpty
      title="No bindings"
      why="Nobody gets a role at sign-in until a binding matches them."
      action={docsAction('AUTHZ.md', 'Read how bindings work')}
    />
  ) : (
    <Table sticky="wide">
      <thead>
        <tr>
          <th scope="col">Provider</th>
          <th scope="col">When</th>
          <th scope="col">Role</th>
          <th scope="col">Repositories</th>
          {access.editable ? <th scope="col" /> : null}
        </tr>
      </thead>
      <tbody>
        {draft.map((b, i) => (
          <tr key={`${b.provider}-${b.kind}-${b.value}-${i}`} className="ac-top">
            <td className="mono">{b.provider}</td>
            <td>
              <span className="muted ac-label">{kindLabel[b.kind]}</span>{' '}
              <span className="mono">{b.value}</span>
            </td>
            <td>
              <span className="ac-badges">
                <Badge tone={b.role === 'admin' ? 'accent' : 'neutral'}>{b.role}</Badge>
                {b.withoutGitHub ? <Badge tone="warn">No GitHub account needed</Badge> : null}
              </span>
            </td>
            <td>{b.repos.length > 0 ? <ChipList values={b.repos} /> : <span className="muted">All</span>}</td>
            {access.editable ? (
              <td>
                <Button
                  variant="ghost"
                  icon="x"
                  aria-label={`Remove binding ${i + 1}`}
                  onClick={() => onChange(draft.filter((_, at) => at !== i))}
                />
              </td>
            ) : null}
          </tr>
        ))}
      </tbody>
    </Table>
  )

const AddForm = ({ access, draft, onChange }: DraftProps) => {
  const [provider, setProvider] = useState(access.providers[0]?.id ?? '')
  const [kind, setKind] = useState<BindingKind>('group')
  const [value, setValue] = useState('')
  const [role, setRole] = useState('viewer')
  const [repos, setRepos] = useState('')
  const [open, setOpen] = useState(false)
  const openable = mayOpen(kind, access.providers.find((p) => p.id === provider)?.kind ?? '')
  const row: BindingRow = {
    provider,
    kind,
    value: value.trim(),
    role,
    repos: splitGlobs(repos),
    withoutGitHub: openable && open,
  }
  const problem = openingProblem(row, access.appReads)
  const ready = provider !== '' && row.value !== '' && problem === null
  const add = () => {
    onChange([...draft, row])
    setValue('')
    setRepos('')
    setOpen(false)
  }
  return (
    <form
      className="ac-form"
      onSubmit={(e) => {
        e.preventDefault()
        if (ready) add()
      }}
    >
      <SelectField
        label="Provider"
        value={provider}
        options={access.providers.map((p) => ({ value: p.id, label: p.name }))}
        onChange={setProvider}
      />
      <SelectField
        label="Match"
        value={kind}
        options={bindingKinds.map((k) => ({ value: k, label: kindLabel[k] }))}
        onChange={(v) => setKind(bindingKinds.find((k) => k === v) ?? 'group')}
      />
      <TextField label="Value" value={value} onChange={setValue} placeholder={kindHint[kind]} />
      <SelectField
        label="Role"
        value={role}
        options={access.roleNames.map((r) => ({ value: r, label: r }))}
        onChange={setRole}
      />
      <TextField
        label={row.withoutGitHub ? 'Repositories (full names)' : 'Repositories (globs, optional)'}
        value={repos}
        onChange={setRepos}
        placeholder={row.withoutGitHub ? 'acme/site, acme/api' : 'acme/*'}
      />
      {openable ? <Switch label="Open without a GitHub account" checked={open} onChange={setOpen} /> : null}
      <Button type="submit" icon="plus" disabled={!ready}>
        Add
      </Button>
      {row.withoutGitHub ? (
        <div className="ac-wide" aria-live="polite">
          <Note>
            {problem ??
              'These people read runs, timings, tests and diagnosis of the named repositories through the GitHub App. They get no source text, raw logs, exports or actions, and each read is audited.'}
          </Note>
        </div>
      ) : null}
    </form>
  )
}

/** Bindings turn a group, team, organization or email domain into a role; edits save in one admin-only, audited write. */
export const BindingsCell = ({ access }: { access: Access }) => {
  const [edits, setDraft] = useState<BindingRow[] | null>(null)
  const [save, { isLoading, isError, error, isSuccess, reset }] = useSaveBindingsMutation()
  const draft = edits ?? access.bindings
  const dirty = edits !== null && !same(edits, access.bindings)
  const persist = () =>
    void save(draft)
      .unwrap()
      .then(
        () => setDraft(null),
        () => undefined,
      )
  return (
    <Cell
      id="access-bindings"
      title="Bindings"
      info="Evaluated at sign-in and again every few minutes. A person who no longer matches any binding is signed out."
      meta={`${draft.length} bindings`}
      data={access.bindings}
      span="full"
      size="flow"
      reason="The editor keeps its add form below the rows, so the page scrolls."
      actions={
        access.editable ? (
          <>
            <Button
              disabled={!dirty || isLoading}
              onClick={() => {
                setDraft(null)
                reset()
              }}
            >
              Discard
            </Button>
            <Button variant="primary" disabled={!dirty || isLoading} onClick={persist}>
              {isLoading ? 'Saving' : 'Save bindings'}
            </Button>
          </>
        ) : undefined
      }
    >
      <BindingsTable access={access} draft={draft} onChange={setDraft} />
      {access.editable ? <AddForm access={access} draft={draft} onChange={setDraft} /> : null}
      {access.editable && !access.persistent ? (
        <Note>Saved bindings last until the server restarts. Set auth.bindings_file to keep them.</Note>
      ) : null}
      {!access.editable ? (
        <Note>This server does not use bindings; access follows the policy file.</Note>
      ) : null}
      {isSuccess && !dirty ? <Note>Bindings saved and audited.</Note> : null}
      {isError ? <ErrorState error={error} onRetry={persist} /> : null}
    </Cell>
  )
}
