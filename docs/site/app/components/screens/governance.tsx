import { ShieldCheck } from '@/components/marks';

const bindings = [
  { provider: 'GitHub', kind: 'GitHub team', principal: 'platform/owners', role: 'admin', repositories: 'platform/*' },
  { provider: 'OIDC', kind: 'IdP group', principal: 'engineering', role: 'maintainer', repositories: 'platform/api' },
  { provider: 'OIDC', kind: 'IdP group', principal: 'security', role: 'auditor', repositories: 'All' },
];

const events = [
  { time: '14:32:08', actor: 'morgan', action: 'read_runs', target: 'platform/api', decision: 'allow' },
  { time: '14:31:56', actor: 'alex', action: 'admin_audit', target: 'platform', decision: 'allow' },
  { time: '14:31:42', actor: 'sam', action: 'read_samples', target: 'platform/infra', decision: 'deny' },
];

/** Access bindings and audit events using the product's administration layout. */
export function Governance() {
  return (
    <figure className="enterprise-screen" aria-label="Access roles, identity bindings and recent audit events">
      <figcaption><ShieldCheck /> Organization settings <span>platform</span></figcaption>
      <div className="governance-access">
        <div className="governance-heading"><strong>Access bindings</strong><span>{bindings.length} bindings</span></div>
        <div className="governance-roles" role="group" aria-label="Built-in roles">
          {['viewer', 'maintainer', 'admin', 'auditor'].map((role) => (
            <span className={`mock-badge${role === 'admin' ? ' mock-badge-accent' : ''}`} key={role}>{role}</span>
          ))}
        </div>
        <table>
          <thead><tr><th scope="col">Provider / match</th><th scope="col">Role</th><th scope="col">Repositories</th></tr></thead>
          <tbody>
            {bindings.map((binding) => (
              <tr key={binding.principal}>
                <td><span className="governance-provider">{binding.provider} · {binding.kind}</span><code>{binding.principal}</code></td>
                <td><span className={`mock-badge${binding.role === 'admin' ? ' mock-badge-accent' : ''}`}>{binding.role}</span></td>
                <td><code>{binding.repositories}</code></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="governance-audit">
        <div className="governance-heading"><strong>Audit log</strong><span className="mock-badge mock-badge-ok">Chain intact · 3</span></div>
        <ol aria-label="Recent audit events">
          {events.map((event) => (
            <li key={event.time}>
              <time>{event.time}</time>
              <span>
                <strong>{event.actor}</strong>
                <code>{event.target} · {event.decision}</code>
              </span>
              <span className={`mock-badge mock-badge-${event.decision === 'allow' ? 'ok' : 'danger'}`}>{event.action}</span>
            </li>
          ))}
        </ol>
      </div>
    </figure>
  );
}
