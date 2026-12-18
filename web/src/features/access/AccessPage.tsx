import { Badge, Cell, Empty, ErrorState, Page, Skeleton } from '../../ui'
import { isNotFound, usePolicyQuery } from './api'
import type { Condition, PolicyRule, RoleRow } from './types'
import './access.css'

const Chips = ({ values }: { values: string[] }) => (
  <span className="ac-chips">
    {values.map((v) => (
      <Badge key={v} tone="neutral">
        <span className="mono">{v}</span>
      </Badge>
    ))}
  </span>
)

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

const NoPolicy = () => (
  <Cell title="Access policy">
    <Empty title="Policy not exposed">
      This server does not expose its access policy yet; it is defined in the policy file (see docs/AUTHZ.md).
    </Empty>
  </Cell>
)

/** Roles and rules of the server access policy, read only. */
export const AccessPage = () => {
  const { data, isLoading, isError, error, refetch } = usePolicyQuery()
  const body = () => {
    if (isLoading)
      return (
        <Cell title="Access policy">
          <Skeleton lines={6} />
        </Cell>
      )
    if (isError && isNotFound(error)) return <NoPolicy />
    if (isError)
      return (
        <Cell title="Access policy">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      )
    if (!data) return <NoPolicy />
    return (
      <>
        <Cell
          id="access-roles"
          title="Roles"
          info="A role maps identity provider groups to a fixed set of actions."
          data={data.roles}
        >
          <Roles roles={data.roles} />
        </Cell>
        <Cell
          id="access-rules"
          title="Rules"
          info="Any matching deny wins; otherwise the first matching allow decides; otherwise the request is denied."
          meta={`${data.rules.length} rules`}
          data={data.rules}
        >
          <Rules rules={data.rules} />
        </Cell>
      </>
    )
  }
  return (
    <Page
      title="Access"
      subtitle="Who may read what. Every request needs the policy and GitHub to agree; the default answer is no."
      width="narrow"
    >
      {body()}
    </Page>
  )
}
