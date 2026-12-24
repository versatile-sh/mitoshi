import { Link } from '@/components/site-link';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

/** The tools of each group, by the id of their mark in `public/marks.svg`. */
export const groups = [
  { id: 'runs', to: docRoutes.dataSources, tools: { githubactions: 'GitHub Actions', github: 'GitHub Enterprise Server' } },
  { id: 'tests', to: docRoutes.tests, tools: { playwright: 'Playwright', cypress: 'Cypress', jest: 'Jest', pytest: 'pytest', go: 'Go' } },
  { id: 'team', to: docRoutes.alerting, tools: { slack: 'Slack', teams: 'Microsoft Teams', pagerduty: 'PagerDuty', opsgenie: 'Opsgenie' } },
  { id: 'numbers', to: docRoutes.export, tools: { grafana: 'Grafana', prometheus: 'Prometheus', opentelemetry: 'OpenTelemetry' } },
  { id: 'people', to: docRoutes.identity, tools: { okta: 'Okta', keycloak: 'Keycloak', entra: 'Microsoft Entra ID', google: 'Google Workspace' } },
  { id: 'agents', to: docRoutes.agents, tools: { claude: 'Claude Code', cursor: 'Cursor', vscode: 'VS Code' } },
] as const;

/** The tools a team already has, one row for each thing Mitoshi does with them; the name of a row leads to the page that sets it up. */
export function WorksWith() {
  const text = useText().worksWith;
  return (
    <section id="integrations" className="works-with" aria-labelledby="works-with">
      <h2 id="works-with">{text.title}</h2>
      <ul className="uses">
        {groups.map(({ id, to, tools }) => (
          <li key={id}>
            <h3>
              <Link to={to}>{text.groups[id]}</Link>
            </h3>
            <ul>
              {Object.entries(tools).map(([mark, name]) => (
                <li key={mark}>
                  <svg aria-hidden="true">
                    <use href={`/marks.svg#${mark}`} />
                  </svg>
                  {name}
                </li>
              ))}
            </ul>
          </li>
        ))}
      </ul>
    </section>
  );
}
