import { Badge, Cell, Empty, ErrorState, Page, Skeleton } from '../../ui'
import { isNotFound, useAccessQuery } from './api'
import { BindingsCell } from './BindingsCell'
import { Chips } from './Chips'
import { ProvidersCell } from './ProvidersCell'
import { ResolveCell } from './ResolveCell'
import type { Access, Condition, PolicyRule, RoleRow } from './types'
import { UsersCell } from './UsersCell'
import './access.css'

const Conditions = ({ items }: { items: Condition[] }) =>
  items.length === 0 ? (
    <span className="muted">Any</span>
  ) : (
    <ul className="ac-conds">
      {items.map((c) => (
        <li key={c.label}>
          <span className="muted ac-label">{c.label}</span>
          <Chips values={c.values} />
        </li>
      ))}
    </ul>
  )

const Roles = ({ roles }: { roles: RoleRow[] }) =>
  roles.length === 0 ? (
    <Empty title="No roles">The policy defines no role.</Empty>
  ) : (
    <div className="dt-wrap">
      <table className="dt">
        <thead>
          <tr>
            <th scope="col">Role</th>
            <th scope="col">Actions it grants</th>
          </tr>
        </thead>
        <tbody>
          {roles.map((r) => (
            <tr key={r.name}>
              <td className="mono ac-nowrap">{r.name}</td>
              <td>
                {r.actions.length > 0 ? <Chips values={r.actions} /> : <span className="muted">None</span>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )

const RuleActions = ({ rule }: { rule: PolicyRule }) =>
  rule.actions.length > 0 ? (
    <Chips values={rule.actions} />
  ) : (
    <span className="muted">{rule.effect === 'deny' ? 'All actions' : 'Actions of the listed roles'}</span>
  )

const Rules = ({ rules }: { rules: PolicyRule[] }) =>
  rules.length === 0 ? (
    <Empty title="No rules">Without a rule every request is denied.</Empty>
  ) : (
    <div className="dt-wrap">
      <table className="dt">
        <thead>
          <tr>
            <th scope="col">Rule</th>
            <th scope="col">Effect</th>
            <th scope="col">Subject</th>
            <th scope="col">Resource</th>
            <th scope="col">Actions</th>
          </tr>
        </thead>
        <tbody>
          {rules.map((r) => (
            <tr key={r.id} className="ac-top">
              <td className="mono ac-nowrap">{r.id}</td>
              <td>
                <Badge tone={r.effect === 'deny' ? 'danger' : 'ok'}>{r.effect}</Badge>
              </td>
              <td>
                <Conditions items={r.subject} />
              </td>
              <td>
                <Conditions items={r.resource} />
              </td>
              <td>
                <RuleActions rule={r} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )

const NoAccess = () => (
  <Cell title="Access">
    <Empty title="You do not have access to this page">
      Managing access needs the admin role on this server. Ask an administrator, or see docs/AUTH.md.
    </Empty>
  </Cell>
)

const PolicyCells = ({ access }: { access: Access }) =>
  access.policy ? (
    <>
      <Cell
        id="access-roles"
        title="Roles"
        info="A role maps identity provider groups and bindings to a fixed set of actions."
        data={access.policy.roles}
      >
        <Roles roles={access.policy.roles} />
      </Cell>
      <Cell
        id="access-rules"
        title="Rules"
        info="Any matching deny wins; otherwise the first matching allow decides; otherwise the request is denied."
        meta={`${access.policy.rules.length} rules`}
        data={access.policy.rules}
      >
        <Rules rules={access.policy.rules} />
      </Cell>
    </>
  ) : null

/** Providers, bindings, signed-in people with their resolved role, a who-gets-what dry run and the policy; writes are admin-only and audited. */
export const AccessPage = () => {
  const { data, isLoading, isError, error, refetch } = useAccessQuery()
  const body = () => {
    if (isLoading)
      return (
        <Cell title="Access">
          <Skeleton lines={6} />
        </Cell>
      )
    if (isError && isNotFound(error)) return <NoAccess />
    if (isError)
      return (
        <Cell title="Access">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      )
    if (!data) return <NoAccess />
    return (
      <>
        <ProvidersCell providers={data.providers} />
        <BindingsCell key={JSON.stringify(data.bindings)} access={data} />
        <UsersCell users={data.users} />
        <ResolveCell providers={data.providers} />
        <PolicyCells access={data} />
      </>
    )
  }
  return (
    <Page
      title="Access"
      subtitle="Who may read what. Every request needs the bindings and policy and GitHub to agree; the default answer is no."
      width="narrow"
    >
      {body()}
    </Page>
  )
}
