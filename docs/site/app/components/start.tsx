import { CopyCommand } from '@/components/ui';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';
import { released } from '@/lib/shared';

const steps = released
  ? [
      ['Install it', 'curl -fsSL mitoshi.versatile.sh/install | sh'],
      ['Open the dashboard', 'mitoshi serve --open'],
    ]
  : [
      ['Get the source', 'git clone https://github.com/versatile-sh/mitoshi && cd mitoshi'],
      ['Build the dashboard, with pnpm', '(cd web && pnpm install --frozen-lockfile && pnpm build)'],
      ['Open it, with Go 1.27', 'go run ./cmd/mitoshi serve --open'],
    ];

/** The commands that open the dashboard today and the two pages that go further. */
export function Start() {
  return (
    <section id="start" className="start" aria-labelledby="start-title">
      <h2 id="start-title">Follow your next run.</h2>
      <ol>
        {steps.map(([label, command]) => (
          <li key={label}>
            <p>{label}</p>
            <CopyCommand command={command!} />
          </li>
        ))}
      </ol>
      <p>
        It opens on 127.0.0.1:7788 with every repository your GitHub token can see. Your workflows stay as they are.{' '}
        <Link to={docRoutes.quickStart}>Read the quick start</Link> or <Link to={docRoutes.deploy}>run it for a team</Link>.
      </p>
    </section>
  );
}
