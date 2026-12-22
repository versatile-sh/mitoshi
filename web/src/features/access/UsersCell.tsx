import { useConfig } from '../../app/config'
import { Badge, Button, Cell, ErrorState, Table, Tip } from '../../ui'
import { useRevokeSessionsMutation } from './api'
import type { UserRow } from './types'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const who = (u: UserRow): string => u.login || u.sub

const account = (u: UserRow): string | null => (u.withoutGitHub ? 'No GitHub account' : null)

const since = (iso: string): string => (iso ? iso.slice(0, 16).replace('T', ' ') : '–')

/** People with a live session, the role their bindings resolved to and why; an admin can end a session. */
export const UsersCell = ({ users }: { users: UserRow[] }) => {
  const [revoke, { isLoading, isError, error }] = useRevokeSessionsMutation()
  const demo = useConfig().mode === 'demo'
  return (
    <Cell
      id="access-users"
      title="Signed-in people"
      info="Live sessions only. The role is the highest one the bindings resolved; the sources say which binding gave it."
      meta={`${users.length} people`}
      data={users}
      span="full"
    >
      {users.length === 0 ? (
        <GuidedEmpty
          title="Nobody is signed in"
          why="Sessions appear here after the first sign-in."
          action={docsAction('AUTH.md', 'Read how sign-in works')}
        />
      ) : (
        <Table sticky="wide">
          <thead>
            <tr>
              <th scope="col">Person</th>
              <th scope="col">Provider</th>
              <th scope="col">Role</th>
              <th scope="col">Source</th>
              <th scope="col">Since (UTC)</th>
              <th scope="col" />
            </tr>
          </thead>
          <tbody>
            {users.map((u) => (
              <tr key={`${u.provider}-${u.login}-${u.sub}`} className="ac-top">
                <td>
                  <span className="mono">{who(u)}</span>
                  {u.email ? <span className="muted ac-label"> {u.email}</span> : null}
                  {account(u) ? <span className="muted ac-label"> · {account(u)}</span> : null}
                </td>
                <td className="mono">{u.provider}</td>
                <td>
                  {u.roles.length > 0 ? (
                    u.roles.map((r) => (
                      <Badge key={r} tone={r === 'admin' ? 'accent' : 'neutral'}>
                        {r}
                      </Badge>
                    ))
                  ) : (
                    <span className="muted">Policy only</span>
                  )}
                </td>
                <td>
                  <ul className="ac-conds">
                    {u.grants.map((g) => (
                      <li key={g.source}>
                        <span className="mono">{g.source}</span>
                        {g.repos.length > 0 ? (
                          <span className="muted"> limited to {g.repos.join(', ')}</span>
                        ) : null}
                      </li>
                    ))}
                  </ul>
                </td>
                <td className="mono ac-nowrap">{since(u.since)}</td>
                <td>
                  {demo ? (
                    <Tip tip="The demo is read only: run mitoshi serve to end a session.">
                      <Button
                        variant="ghost"
                        icon="x-circle"
                        disabled
                        aria-label={`End sessions of ${who(u)}`}
                      />
                    </Tip>
                  ) : (
                    <Button
                      variant="ghost"
                      icon="x-circle"
                      disabled={isLoading}
                      aria-label={`End sessions of ${who(u)}`}
                      onClick={() => void revoke(u.login ? { login: u.login } : { sub: u.sub })}
                    />
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
      {isError ? <ErrorState error={error} /> : null}
    </Cell>
  )
}
