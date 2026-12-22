import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';

const rows = [
  ['Start it', 'A single program for Linux and macOS', 'Docker Compose, Helm, systemd or Render'],
  ['Sign in', 'Nobody has to. It listens on your machine only', 'GitHub, Okta, Keycloak, Microsoft Entra ID, Google Workspace'],
  ['Who sees what', 'What your GitHub token can read', 'What GitHub and your own policy both allow, asked on every request'],
  ['History', 'In memory, or in a folder you name', 'Postgres, with its own time to keep for each kind of data'],
  ['Audit log', 'Not kept. There is only you', 'Every row hashed to the one before it, and sent on to your own systems'],
  ['GitHub', 'github.com or your GitHub Enterprise Server'],
  ['Make it yours', 'Extensions add detectors, test readers, messages and panels, without a restart'],
] as const;

/** One person and a whole company side by side, one row for each thing they ask. */
export function Scale() {
  return (
    <section id="enterprise" className="scale" aria-labelledby="scale-title">
      <div className="words">
        <h2 id="scale-title">One laptop or a whole company.</h2>
        <p>
          The same program does both, and nothing is sent to us. <Link to={docRoutes.enterprise}>What a review of it needs</Link>.
        </p>
      </div>
      <table>
        <thead>
          <tr>
            <td />
            <th scope="col">
              On your machine <code>mitoshi serve</code>
            </th>
            <th scope="col">
              On your server <code>mitoshi server</code>
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([name, laptop, company]) => (
            <tr key={name}>
              <th scope="row">{name}</th>
              <td colSpan={company ? 1 : 2}>{laptop}</td>
              {company && <td>{company}</td>}
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
