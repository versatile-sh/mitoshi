import { ArrowRight } from '@/components/icons';
import { Database, IdentificationBadge, ShieldCheck } from '@/components/marks';
import { Link } from '@/components/site-link';
import { Governance } from '@/components/screens/governance';
import { docRoutes } from '../../src/nav';

const controls = [
  {
    Icon: IdentificationBadge,
    name: 'Single sign-on',
    text: 'Use GitHub OAuth or an OpenID Connect provider like Okta or Microsoft Entra ID.',
    to: '/docs/security/auth-and-access',
  },
  { Icon: ShieldCheck, name: 'Repository access', text: 'Check GitHub access and your own role policy on each request.', to: docRoutes.authModel },
  {
    Icon: Database,
    name: 'Audit & retention',
    text: 'Export the audit log and set separate retention periods for runs, logs, and samples.',
    to: docRoutes.governance,
  },
];

/** Team deployment controls and documented defaults. */
export function Enterprise() {
  return (
    <section className="enterprise" id="enterprise">
      <div className="frame">
        <div className="enterprise-heading">
          <div className="enterprise-copy">
            <p className="eyebrow">Enterprise</p>
            <h2>Host CI history on your own infrastructure.</h2>
            <p className="lead">Run the team server with Postgres and a read-only GitHub App. Deploy with Docker Compose or Helm.</p>
            <Link className="text-link" to={docRoutes.enterprise}>
              Review enterprise controls <ArrowRight />
            </Link>
          </div>
          <Governance />
        </div>
        <div className="controls">
          {controls.map(({ Icon, name, text, to }) => (
            <Link key={name} to={to}>
              <Icon />
              <h3>
                {name} <ArrowRight />
              </h3>
              <p>{text}</p>
            </Link>
          ))}
        </div>
        <dl className="metrics">
          <div>
            <dt>Built-in roles</dt>
            <dd>4</dd>
          </div>
          <div>
            <dt>Run history by default</dt>
            <dd>365 days</dd>
          </div>
          <div>
            <dt>Sample history by default</dt>
            <dd>30 days</dd>
          </div>
          <div>
            <dt>Log retention by default</dt>
            <dd>7 days</dd>
          </div>
        </dl>
      </div>
    </section>
  );
}
