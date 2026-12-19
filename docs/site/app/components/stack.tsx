import { GitHubMark } from '@/components/logo';

const marks = [
  ['GitHub Actions', ''],
  ['Slack', 'M9 3v7M3 9h7M15 21v-7M21 15h-7M3 15h6M15 3v6M21 9h-2M9 21v-2'],
  ['PagerDuty', 'M5 21v-5M5 11V3h8a5 5 0 0 1 0 10H5'],
  ['Grafana', 'M14 12a2 2 0 1 0-2 3c6 1 7-8 0-8a7 7 0 1 0 7 10M4 15C0 4 17-2 21 10M8 5l2-3 3 2M4 8H2l1 4'],
  ['Prometheus', 'M4 16C1 10 6 8 6 5l3 5 3-8 4 8 2-4q5 6 2 10ZM7 19h10M10 22h4'],
  ['OpenTelemetry', 'M5 19 17 7m-6 0 6 6M14 4l6 6M3 14l7 7M7 10l3 3M18 2l4 4'],
  ['Okta', 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0'],
  ['Entra', 'M2 14 12 3l10 11-10 7Zm0 0 10 2 10-2M12 3l-2 12'],
  ['MCP clients', 'M2 13l9-9c4-4 9 1 5 5l-7 7m-4 0L16 5m0 4c4-4 9 1 5 5l-7 7-3-3'],
] as const;

/** Integration wordmarks with monochrome line symbols. */
export function Stack() {
  return (
    <div className="integrations">
      <p id="integrations-label">Works with</p>
      <ul className="frame" aria-labelledby="integrations-label">
        {marks.map(([name, path]) => (
          <li key={name}>
            {path ? (
              <svg
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth={name === 'Okta' || name === 'Slack' ? 4 : 2.4}
                strokeLinecap="round"
                strokeLinejoin="round"
                aria-hidden="true"
              >
                <path d={path} />
              </svg>
            ) : (
              <GitHubMark />
            )}
            {name}
          </li>
        ))}
      </ul>
    </div>
  );
}
