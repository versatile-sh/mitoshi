import { Cell, Table } from '../../ui'
import type { ProviderRow } from './types'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

/** The sign-in methods the server offers; secrets are never part of this list. */
export const ProvidersCell = ({ providers }: { providers: ProviderRow[] }) => (
  <Cell
    id="access-providers"
    title="Sign-in providers"
    info="Set in the server config under auth.providers. Secrets are read from environment variables and never shown."
    meta={`${providers.length} providers`}
    data={providers}
    scroll
  >
    {providers.length === 0 ? (
      <GuidedEmpty
        title="No providers"
        why="The server config lists no identity provider, so nobody can sign in."
        action={docsAction('AUTH.md', 'Read how to add a provider')}
      />
    ) : (
      <Table sticky>
        <thead>
          <tr>
            <th scope="col">Provider</th>
            <th scope="col">Kind</th>
            <th scope="col">Id</th>
            <th scope="col">Sign-in path</th>
          </tr>
        </thead>
        <tbody>
          {providers.map((p) => (
            <tr key={p.id}>
              <td>{p.name}</td>
              <td className="mono">{p.kind}</td>
              <td className="mono">{p.id}</td>
              <td className="mono muted">{p.url}</td>
            </tr>
          ))}
        </tbody>
      </Table>
    )}
  </Cell>
)
