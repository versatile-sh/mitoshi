import { useState, type FormEvent } from 'react'
import { Badge, Button, Cell, Empty, ErrorState, Page, Skeleton } from '../../ui'
import { isNotFound } from '../access/api'
import { usePolicyCheckMutation, usePolicyViewQuery } from './api'
import {
  checkBody,
  policyActions,
  type CheckInput,
  type CheckResult,
  type PolicyRuleView,
  type PolicyView,
} from './governance'
import './policy.css'

const Chips = ({ values, none }: { values: string[]; none: string }) =>
  values.length === 0 ? (
    <span className="muted">{none}</span>
  ) : (
    <span className="pol-chips">
      {values.map((v) => (
        <Badge key={v} tone="neutral">
          <span className="mono">{v}</span>
        </Badge>
      ))}
    </span>
  )

const Rules = ({ rules }: { rules: PolicyRuleView[] }) =>
  rules.length === 0 ? (
    <Empty title="No rules">Without a rule every request is denied.</Empty>
  ) : (
    <div className="dt-wrap">
      <table className="dt">
        <thead>
          <tr>
            <th scope="col">Order</th>
            <th scope="col">Rule</th>
            <th scope="col">Effect</th>
            <th scope="col">Subject</th>
            <th scope="col">Resource</th>
            <th scope="col">Actions</th>
          </tr>
        </thead>
        <tbody>
          {rules.map((r, i) => (
            <tr key={r.id} className="pol-top">
              <td className="mono">{i + 1}</td>
              <td className="mono">{r.id}</td>
              <td>
                <Badge tone={r.effect === 'deny' ? 'danger' : 'ok'}>{r.effect}</Badge>
              </td>
              <td>
                <Chips values={r.subject} none="Any" />
              </td>
              <td>
                <Chips values={r.resource} none="Any" />
              </td>
              <td>
                <Chips
                  values={r.actions}
                  none={r.effect === 'deny' ? 'All actions' : 'Actions of the roles'}
                />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )

const Roles = ({ policy }: { policy: PolicyView }) =>
  policy.roles.length === 0 ? (
    <Empty title="No roles">The policy maps no group to a role.</Empty>
  ) : (
    <div className="dt-wrap">
      <table className="dt">
        <thead>
          <tr>
            <th scope="col">Role</th>
            <th scope="col">Identity groups</th>
            <th scope="col">Grants</th>
          </tr>
        </thead>
        <tbody>
          {policy.roles.map((r) => (
            <tr key={r.name} className="pol-top">
              <td className="mono">{r.name}</td>
              <td>
                <Chips values={r.groups} none="No group maps here" />
              </td>
              <td>
                <Chips values={r.grants} none="Nothing" />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )

const initial: CheckInput = {
  login: '',
  email: '',
  groups: '',
  action: 'read_runs',
  owner: '',
  name: '',
  topics: '',
  visibility: 'private',
}

const Verdict = ({ result }: { result: CheckResult }) => (
  <div className="pol-verdict" role="status">
    <Badge tone={result.allow ? 'ok' : 'danger'}>{result.allow ? 'Allowed' : 'Denied'}</Badge>
    <span>
      by <span className="mono">{result.rule}</span>
      {result.reason ? <span className="muted"> · {result.reason}</span> : null}
    </span>
    {result.roles.length > 0 ? (
      <span className="muted">
        roles from groups: <span className="mono">{result.roles.join(', ')}</span>
      </span>
    ) : null}
    {result.matched ? (
      <span className="muted">
        matched rule: {result.matched.effect}, subject {result.matched.subject.join('; ') || 'any'}
      </span>
    ) : null}
  </div>
)

const Field = ({
  label,
  value,
  onChange,
  placeholder,
}: {
  label: string
  value: string
  onChange: (v: string) => void
  placeholder?: string
}) => (
  <label className="pol-field">
    <span className="muted">{label}</span>
    <input type="text" value={value} placeholder={placeholder} onChange={(e) => onChange(e.target.value)} />
  </label>
)

const DryRun = () => {
  const [input, setInput] = useState(initial)
  const [check, { data, isLoading, isError, error, reset }] = usePolicyCheckMutation()
  const set = (patch: Partial<CheckInput>) => {
    reset()
    setInput((i) => ({ ...i, ...patch }))
  }
  const run = (e: FormEvent) => {
    e.preventDefault()
    void check(checkBody(input))
  }
  return (
    <form className="pol-form" onSubmit={run} aria-label="Policy dry run">
      <Field label="Login" value={input.login} onChange={(login) => set({ login })} />
      <Field
        label="Email"
        value={input.email}
        onChange={(email) => set({ email })}
        placeholder="ana@corp.example"
      />
      <Field label="Groups (comma separated)" value={input.groups} onChange={(groups) => set({ groups })} />
      <label className="pol-field">
        <span className="muted">Action</span>
        <select value={input.action} onChange={(e) => set({ action: e.target.value })}>
          {policyActions.map((a) => (
            <option key={a} value={a}>
              {a}
            </option>
          ))}
        </select>
      </label>
      <Field label="Owner" value={input.owner} onChange={(owner) => set({ owner })} />
      <Field label="Repository" value={input.name} onChange={(name) => set({ name })} />
      <Field label="Topics (comma separated)" value={input.topics} onChange={(topics) => set({ topics })} />
      <label className="pol-field">
        <span className="muted">Visibility</span>
        <select value={input.visibility} onChange={(e) => set({ visibility: e.target.value })}>
          <option value="private">private</option>
          <option value="internal">internal</option>
          <option value="public">public</option>
        </select>
      </label>
      <div className="pol-run">
        <Button type="submit" variant="primary" disabled={isLoading}>
          Check
        </Button>
        {isError ? <ErrorState error={error} /> : data ? <Verdict result={data} /> : null}
      </div>
    </form>
  )
}

/** The policy as the server loaded it, read only, with a dry run that never changes anything. */
export const PolicyPage = () => {
  const { data, isLoading, isError, error, refetch } = usePolicyViewQuery()
  return (
    <Page
      title="Policy"
      subtitle="Access rules as code. Deny by default; a matching deny rule wins; the order is the order in the file."
      width="wide"
    >
      {isLoading ? (
        <Cell title="Rules">
          <Skeleton lines={6} />
        </Cell>
      ) : isError && isNotFound(error) ? (
        <Cell title="Rules">
          <Empty title="You do not have access to the policy">
            Reading the policy needs the admin or auditor role on this server.
          </Empty>
        </Cell>
      ) : isError || !data ? (
        <Cell title="Rules">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      ) : (
        <>
          <Cell
            id="policy-dry-run"
            title="Dry run"
            info="Evaluates the loaded policy for a made-up subject and repository. The server records the check but changes nothing."
          >
            <DryRun />
          </Cell>
          <Cell id="policy-rules" title="Rules" meta={`${data.rules.length}`} data={data.rules}>
            <Rules rules={data.rules} />
          </Cell>
          <Cell id="policy-roles" title="Roles" data={data.roles}>
            <Roles policy={data} />
          </Cell>
        </>
      )}
    </Page>
  )
}
