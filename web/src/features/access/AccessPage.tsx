import { Badge, Cell, ChipList, ErrorState, NoAccess, Page, Skeleton, Table } from '../../ui'
import { isNotFound } from '../../lib/problem'
import { useAccessQuery } from './api'
import { BindingsCell } from './BindingsCell'
import { ErasureCell } from './ErasureCell'
import { ProvidersCell } from './ProvidersCell'
import { ResolveCell } from './ResolveCell'
import type { Access, Condition, PolicyRule, RoleRow } from './types'
import { UsersCell } from './UsersCell'
import { AdminTokensCell } from '../tokens/AdminTokensCell'
import { ServiceAccountsCell } from '../tokens/ServiceAccountsCell'
import './access.css'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const Conditions = ({ items }: { items: Condition[] }) =>
  items.length === 0 ? (
    <span className="muted">Any</span>
  ) : (
    <ul className="ac-conds">
      {items.map((c) => (
        <li key={c.label}>
          <span className="muted ac-label">{c.label}</span>
          <ChipList values={c.values} />
        </li>
      ))}
    </ul>
  )

const Roles = ({ roles }: { roles: RoleRow[] }) =>
  roles.length === 0 ? (
    <GuidedEmpty
      title="No roles"
      why="The policy defines no role, so no one can be granted access."
      action={docsAction('AUTHZ.md', 'Read how roles work', '#policy-file')}
    />
  ) : (
    <Table sticky="wide">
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
              {r.actions.length > 0 ? <ChipList values={r.actions} /> : <span className="muted">None</span>}
            </td>
          </tr>
        ))}
      </tbody>
    </Table>
  )

const RuleActions = ({ rule }: { rule: PolicyRule }) =>
  rule.actions.length > 0 ? (
    <ChipList values={rule.actions} />
  ) : (
    <span className="muted">{rule.effect === 'deny' ? 'All actions' : 'Actions of the listed roles'}</span>
  )

const Rules = ({ rules }: { rules: PolicyRule[] }) =>
  rules.length === 0 ? (
    <GuidedEmpty
      title="No rules"
      why="Without a rule every request is denied."
      action={docsAction('AUTHZ.md', 'Read how rules work', '#policy-file')}
    />
  ) : (
    <Table>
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
    </Table>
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
    if (isError && isNotFound(error))
      return <NoAccess cell="Access" what="this page" need="Managing access" roles="admin" />
    if (isError)
      return (
        <Cell title="Access">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      )
    if (!data) return <NoAccess cell="Access" what="this page" need="Managing access" roles="admin" />
    return (
      <>
        <ProvidersCell providers={data.providers} />
        <BindingsCell key={JSON.stringify(data.bindings)} access={data} />
        <UsersCell users={data.users} />
        <ServiceAccountsCell />
        <AdminTokensCell />
        <ResolveCell providers={data.providers} />
        <PolicyCells access={data} />
        <ErasureCell />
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
