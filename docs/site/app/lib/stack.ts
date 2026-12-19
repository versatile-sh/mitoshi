export const stack = {
  title: 'Keep the history in the tools you already run.',
  lead: 'Mitoshi explains the run that just happened. Turn on the Prometheus or OTLP export and the same facts reach the dashboards and alerts your team already reads. Both exports are off until you enable them.',
  facts: [
    { title: 'Prometheus', text: 'Add the series to /metrics and scrape them with the token you already use for ingest.' },
    { title: 'OTLP', text: 'Send each run as a trace, plus the same metrics, to any OTLP/HTTP collector.' },
    { title: 'Incident tools', text: 'Open and resolve incidents in incident.io, PagerDuty or Opsgenie from the same notification rules.' },
  ],
  note: 'The panels are drawn with sample data from the dashboard that ships in deploy/grafana. The dashboard and its alert rules are not verified against a live Grafana yet: import them into a test folder first.',
  link: 'Read the export settings',
  series: ['mitoshi_ci_runs_total', 'mitoshi_ci_run_duration_seconds_bucket', 'mitoshi_ci_default_branch_red', 'mitoshi_ci_flaky_reruns_total'],
} as const;

export type Tone = 'ok' | 'warn' | 'danger' | 'neutral';

export const dashboardVariables = [
  { name: 'Data source', value: 'Prometheus' },
  { name: 'Repository', value: 'All' },
  { name: 'Workflow', value: 'All' },
  { name: 'Branch type', value: 'All' },
  { name: 'Compare to', value: '1w' },
] as const;

export const statPanels = [
  { title: 'Failure rate', value: '24', unit: '%', change: 'up 4 points on 1w', tone: 'warn', metric: 'mitoshi_ci_runs_total', points: [18, 19, 17, 21, 20, 22, 21, 24] },
  { title: 'Runs', value: '212', unit: '', change: 'up 9 on 1w', tone: 'neutral', metric: 'mitoshi_ci_runs_total', points: [28, 31, 27, 30, 33, 29, 34, 32] },
  { title: 'p95 run duration', value: '35m 05s', unit: '', change: 'up 12% on 1w', tone: 'warn', metric: 'mitoshi_ci_run_duration_seconds', points: [30, 31, 33, 32, 34, 33, 35, 35] },
  { title: 'Flaky reruns', value: '9', unit: '', change: 'down 2 on 1w', tone: 'ok', metric: 'mitoshi_ci_flaky_reruns_total', points: [4, 3, 2, 2, 1, 2, 1, 1] },
] as const;

export const failureRateSeries = [
  { name: 'demo-api', style: 'solid', points: [12, 14, 13, 18, 22, 19, 24, 27, 26, 31, 28, 24, 22, 24] },
  { name: 'demo-web', style: 'dashed', points: [6, 5, 8, 7, 9, 6, 8, 10, 7, 9, 8, 6, 7, 8] },
  { name: 'demo-worker', style: 'dotted', points: [3, 4, 2, 5, 4, 3, 6, 4, 3, 5, 4, 3, 4, 3] },
] as const;

export const failureAlert = 30;

export const durationSeries = [
  { name: 'p50', style: 'solid', points: [31, 32, 33, 32, 34, 33, 32, 33, 34, 32, 32, 33, 32, 32] },
  { name: 'p95', style: 'dashed', points: [34, 35, 38, 36, 40, 37, 35, 36, 41, 35, 35, 38, 36, 35] },
] as const;

export type Span = { from: number; to: number };

export const defaultBranchLanes = [
  { name: 'ci', red: [{ from: 0.31, to: 0.38 }, { from: 0.7, to: 0.74 }], summary: 'red for 2 h 50 min' },
  { name: 'lint', red: [], summary: 'green all week' },
  { name: 'docs', red: [{ from: 0.52, to: 0.55 }], summary: 'red for 30 min' },
] as const satisfies readonly { name: string; red: readonly Span[]; summary: string }[];

export const alertRules = [
  { name: 'mitoshi-queue-p95', state: 'failed', label: 'Firing', detail: 'queue p95 14 min, limit 5 min' },
  { name: 'mitoshi-run-duration-regression', state: 'running', label: 'Pending', detail: 'p95 1.6 times last week, fires above 1.5' },
  { name: 'mitoshi-default-branch-red', state: 'passed', label: 'Normal', detail: 'every default branch workflow is green' },
  { name: 'mitoshi-export-stale', state: 'passed', label: 'Normal', detail: 'last run exported 3 min ago' },
] as const;
