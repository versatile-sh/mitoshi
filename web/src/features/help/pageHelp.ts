import { isSettingsSection, type RepoTab, type Route, type SettingsSection } from '../../app/route'

export type TourId = 'home' | 'run'

export type PageHelp = {
  title: string
  summary: string
  panels: { name: string; text: string }[]
  reading?: string
  tour?: TourId
}

export type HelpKey =
  | Exclude<Route['name'], 'repo' | 'runs' | 'pick' | 'rules' | 'sinks' | 'notfound'>
  | SettingsSection
  | `repo-${RepoTab}`
  | 'insights'
  | 'logs'

/** The help entry that explains a route; each repository tab has its own. */
export const helpKeyOf = (route: Route): HelpKey => {
  switch (route.name) {
    case 'repo':
      return `repo-${route.tab}`
    case 'runs':
      return 'repo-runs'
    case 'pick':
      return route.tab === 'trends' ? 'repo-trends' : route.tab
    case 'prs':
      return route.repo ? 'repo-prs' : 'prs'
    case 'rules':
    case 'sinks':
      return 'alerting'
    case 'notfound':
      return 'overview'
    case 'settings':
      return route.tab && isSettingsSection(route.tab) ? route.tab : 'settings'
    default:
      return route.name
  }
}

export const PAGE_HELP: Record<HelpKey, PageHelp> = {
  overview: {
    title: 'Home',
    summary: 'A snapshot of every followed repository over the time range chosen in the top bar.',
    panels: [
      {
        name: 'Tiles',
        text: 'Runs, failure rate, median duration, queue time and estimated cost for the range. The failure rate counts finished runs only.',
      },
      {
        name: 'Needs attention',
        text: 'One row for each workflow and branch that is still failing, with how many runs failed in a row and since when; then what has passed since.',
      },
      {
        name: 'Charts',
        text: 'Runs by result, failure rate and run duration over the range. The duration line is the median and its band reaches up to the 95th percentile.',
      },
      {
        name: 'When runs start',
        text: 'Runs by weekday and hour. It is there for a range of at least one week with 50 runs or more.',
      },
      {
        name: 'Dashboard',
        text: 'The second view: the panels set under dashboard.panels in the configuration.',
      },
    ],
    reading:
      'A red failure rate or a slow workflow is a lead, not a verdict: open the run and read its insights, which compare the run with its own history.',
    tour: 'home',
  },
  repos: {
    title: 'Repositories',
    summary: 'What is broken, why, and how every followed repository is doing.',
    panels: [
      {
        name: 'Tiles',
        text: 'Repositories that are failing, that need attention and that get slower, and the share of finished runs that failed. Choose a tile to list its repositories.',
      },
      {
        name: 'Health',
        text: 'Failing: the newest finished run of a workflow on the default branch failed. Needs attention: a run failed in the last 24 hours, or fewer than 80% passed in 7 days. The line under it says which.',
      },
      {
        name: 'Runs, duration and trend',
        text: 'The finished runs over the time range, the failed ones in red. Duration is the median of the workflow that takes most of the run time, and how its newer runs compare with the older ones.',
      },
      {
        name: 'Slow and fragile',
        text: 'Every repository by how long it takes and how often it fails. Start with the ones at the top right.',
      },
    ],
  },
  failures: {
    title: 'Failures',
    summary: 'Why runs fail across the followed repositories, and what is red now.',
    panels: [
      {
        name: 'Tiles',
        text: 'Failed runs, the workflows whose default branch is red now, how long a red default branch takes to turn green, and the failed runs that only a flaky cause broke. Choose a tile to see its runs.',
      },
      {
        name: 'Causes',
        text: 'Each cause cut out of the logs, once, with the runs, branches and pull requests it hits. Open one for the message, how to reproduce it and its newest runs. Switch to Runs for the list of failed runs.',
      },
      {
        name: 'Over time',
        text: 'Failed runs by day and kind, or by the weekday and the hour they happen at. Choose an hour to see its runs.',
      },
      {
        name: 'What fails most',
        text: 'The jobs, the steps and the tests behind most failed runs. Choose a bar to narrow the page to it, choose it again to undo.',
      },
      {
        name: 'Runs read',
        text: 'Reading the logs of a failed run costs a few GitHub requests, so runs nobody opened are read only when you ask, ten at a time.',
      },
    ],
    reading:
      'A run counts once, under its main cause. It counts as flaky when each of its causes also passed on the same commit.',
  },
  insights: {
    title: 'Insights',
    summary: 'What to fix first across the followed repositories, ranked by the time it costs.',
    panels: [
      {
        name: 'Tiles',
        text: 'The time and the money that fixing the largest finding of each workflow would win back per week, how many insights there are with the ones new since last week, and how many repositories have one.',
      },
      {
        name: 'By impact',
        text: 'Every insight with its repository. Open one for what happened, the evidence, why it matters and a fix to copy. Narrow the list by severity, detector or what is new; CSV and Copy all for AI take what is shown.',
      },
      {
        name: 'Savings by detector and by repository',
        text: 'Where the time is. Choose a bar to narrow the page to it, choose it again to undo.',
      },
      {
        name: 'Runs analysed',
        text: 'Reading a run costs a few GitHub requests, so runs nobody opened are read only when you ask, ten at a time.',
      },
    ],
    reading:
      'A saving is an estimate of what you would recover, not a measurement. Findings of one workflow can cover the same minutes, so only its largest one counts in the tiles.',
  },
  logs: {
    title: 'Logs',
    summary: 'Search the job logs of every followed repository. It opens with the newest errors.',
    panels: [
      {
        name: 'Query bar',
        text: 'Free text plus fields such as repo, workflow, job, step, level and run. Prefix a field with minus to exclude it. Clear the query to see every line.',
      },
      {
        name: 'What it covers',
        text: 'The search reads the logs Mitoshi already has and never downloads one. The log of a failed job is here once somebody opened its run or asked to read it, ten runs at a time; a team server can store every log.',
      },
      { name: 'Histogram', text: 'Matching lines over time, with the share that are errors.' },
      {
        name: 'Fields',
        text: 'The most frequent values of each field, the repository among them. Click one to add or remove it from the query.',
      },
      {
        name: 'Lines',
        text: 'The newest lines, or Repeated: the loaded lines that say the same thing as one row, whatever their numbers, times and ids.',
      },
    ],
  },
  'repo-overview': {
    title: 'Repository overview',
    summary: 'One repository at a glance over the time range chosen in the top bar.',
    panels: [
      {
        name: 'Tiles',
        text: 'Runs, failure rate, median duration and estimated cost of this repository for the range.',
      },
      {
        name: 'Recent runs',
        text: 'The newest runs of this repository. Open one to read its jobs and steps.',
      },
    ],
  },
  'repo-runs': {
    title: 'Runs',
    summary: 'The workflow runs of one repository, newest first, updated live.',
    panels: [
      {
        name: 'Runs',
        text: 'Status, duration, the trend against earlier runs of the same workflow, jobs done and findings. Filter by status or search by title.',
      },
      {
        name: 'Trend',
        text: 'Durations of the last runs as bars with the median as a line. Bars over 10% above the median are marked slow; failed runs are marked red.',
      },
    ],
    reading:
      'Better or worse is the duration of a run against the median of earlier comparable runs. It needs a few completed runs before it says anything.',
  },
  run: {
    title: 'Run',
    summary: 'One workflow run with its jobs, steps and findings, updated live while it runs.',
    panels: [
      {
        name: 'Summary',
        text: 'Wall time, queue, runner time and billed minutes; with the sampler, CPU, memory and disk; the jobs; the top insights.',
      },
      {
        name: 'Jobs, List',
        text: 'Steps with duration, share of the job, trend against history and, with the sampler, the footprint of each step.',
      },
      {
        name: 'Jobs, Timeline',
        text: 'The jobs on one time axis, with the critical path marked, queue time optional and a detail panel for the job you pick.',
      },
      { name: 'Jobs, Shards', text: 'Only for matrix groups: the slowest shard against an even split.' },
      {
        name: 'Failures',
        text: 'Failures cut out of the job logs, with a hint to reproduce each, and the raw log.',
      },
      {
        name: 'Insights',
        text: 'Findings grouped as fix first, worth a look and good to know, with the data they are based on.',
      },
      {
        name: 'Tests',
        text: 'The browser and unit tests of the run. It opens on what broke: one entry per cause, with the tests it hit and if the failure is new. Open a test for its attempts, error, steps, screenshots, video and trace; j and k go to the next and the previous failure.',
      },
    ],
    reading:
      'Wall time runs from the first start to the last end. Runner time adds every job, so it is larger when jobs run in parallel. Each insight states where the run is now, where it could be (ideal) and the action to take.',
    tour: 'run',
  },
  prs: {
    title: 'Pull requests',
    summary: 'Every open pull request of the followed repositories, most recently updated first.',
    panels: [
      {
        name: 'Pull requests',
        text: 'Each with its repository, author, branch and the state of its checks. Search by title, repository or author; select one to open it.',
      },
    ],
    reading: 'A repository that fails to load is named above the list; the others still show.',
  },
  flaky: {
    title: 'Flaky tests',
    summary:
      'Tests that failed and passed on the same commit, flakiest first, across the organization or for one repository.',
    panels: [
      {
        name: 'Flaky tests',
        text: 'The flip rate is the share of commits a test ran on where it both failed and passed. Open the history to see every run, and quarantine a test with a reason.',
      },
      {
        name: 'Quarantined',
        text: 'Tests an admin set aside. Their failures show apart in the diagnosis and raise no finding or alert.',
      },
    ],
    reading:
      'The ranking reads the JUnit reports of recent runs, so a repository that uploads none shows nothing. Quarantine hides a failure from alerts, it does not fix the test.',
  },
  profile: {
    title: 'Test profile',
    summary:
      'Which tests take longest, vary most, got slower or fail, and how the test time splits across packages, for the organization or one repository.',
    panels: [
      {
        name: 'Slowest tests',
        text: 'Ranked by the 95th percentile over the analysed runs. Open a row to see its duration over the runs as a sparkline.',
      },
      {
        name: 'Regressions',
        text: 'The latest run of a test against the median of its earlier runs, shown at +50% and at least 50 ms slower.',
      },
      {
        name: 'Time by package',
        text: 'The share of the measured test time each package took.',
      },
    ],
    reading:
      'The profile reads the per-test results the sampler stored while jobs ran, so a repository whose jobs never give a test report to the sampler (go test -json, JUnit XML, TRX, Jest or Vitest JSON, TAP or libtest JSON) shows nothing.',
  },
  e2e: {
    title: 'Browser tests',
    summary:
      'Browser tests of the followed repositories over the time range, read from the Playwright and Cypress reports their runs upload.',
    panels: [
      {
        name: 'Runs',
        text: 'Each run with its results. Open one to see what broke, with the error, the steps and the screenshots. With one repository picked, Badge gives the Markdown that shows its newest result in a README.',
      },
      {
        name: 'Specs',
        text: 'Spec files by their median time.',
      },
      {
        name: 'Tests',
        text: 'Those that fail most, the flaky ones and the slowest. A flaky test has one of two signs, counted apart: passed on a retry of the same run, or failed and passed in separate runs of one commit. A test opens its history.',
      },
      {
        name: 'Errors',
        text: 'The errors that cost the most, with how often and in how many tests and runs each one came. A row opens the tests that had it.',
      },
      {
        name: 'Test history',
        text: 'Every past result of one test, the commit where the present failures began and the same test under each project.',
      },
    ],
    reading:
      'A figure marked n/a or not available is one the report cannot tell; it is never a zero. The JUnit file of either tool has no attempts, steps or media: upload the Playwright blob report or the Cypress results for them.',
  },
  'repo-prs': {
    title: 'Pull requests',
    summary: 'Pull requests of one repository with the state of their checks.',
    panels: [
      {
        name: 'Pull requests',
        text: 'Each with the state of its checks, wall time and resources. Switch between open and finished ones.',
      },
      { name: 'Stats', text: 'How checks behave across the listed pull requests.' },
    ],
  },
  pr: {
    title: 'Pull request',
    summary: 'The workflows, top findings and failing checks of one pull request.',
    panels: [
      { name: 'Workflows', text: 'Every workflow run on the head commit.' },
      {
        name: 'Findings and failing checks',
        text: 'What the latest runs found and which finished checks failed.',
      },
    ],
  },
  'repo-insights': {
    title: 'Insights',
    summary: 'Findings of every detector across runs, grouped, with the time they could save.',
    panels: [
      {
        name: 'Findings by detector',
        text: 'Each detector with its findings across runs: severity, where it happened, how often and how it is moving.',
      },
      {
        name: 'Savings by detector',
        text: 'The time the findings could recover if fixed. Unknown savings stay blank.',
      },
    ],
    reading:
      'A saving is an estimate of what you would recover, not a measurement. Fix the critical and high ones first.',
  },
  'repo-failures': {
    title: 'Failures',
    summary: 'Failed runs and what went wrong, diagnosed from their logs.',
    panels: [
      { name: 'Recent failures', text: 'The newest failed and timed-out runs of the followed repositories.' },
      {
        name: 'Diagnosis',
        text: 'The cause cut out of the logs, by kind: test, lint, build, timeout, infra, dependency, permission or gate.',
      },
    ],
  },
  'repo-logs': {
    title: 'Logs',
    summary: 'Search log lines by text and by field.',
    panels: [
      {
        name: 'Query bar',
        text: 'Free text plus fields such as repo, workflow, job, step, level and run. Prefix a field with minus to exclude it. Example: job:build -level:info timeout.',
      },
      { name: 'Histogram', text: 'Matching lines over time, with the share that are errors.' },
      {
        name: 'Fields',
        text: 'The most frequent values of each field. Click one to add or remove it from the query.',
      },
      {
        name: 'Lines',
        text: 'The newest lines, or Repeated: the loaded lines that say the same thing as one row, whatever their numbers, times and ids.',
      },
    ],
  },
  'repo-workflows': {
    title: 'Workflows',
    summary: 'Every workflow of one repository with its last run, success rate, triggers and file.',
    panels: [
      {
        name: 'Workflows',
        text: 'Last run, success rate and median duration over the time range, the triggers read from the file (with the next scheduled run in your time zone) and whether the workflow is disabled.',
      },
      {
        name: 'Runs and file',
        text: 'Select a workflow to read its runs, or its file with the detector findings placed on the job they concern.',
      },
    ],
  },
  'repo-trends': {
    title: 'Trends',
    summary: 'How duration and failures move over the time range.',
    panels: [
      { name: 'Duration', text: 'The run durations of each followed repository over the range.' },
      { name: 'Median duration by workflow', text: 'Which workflows are slowest at the median.' },
      { name: 'Failure rate', text: 'The share of finished runs that failed, by day.' },
    ],
  },
  queue: {
    title: 'Queue time',
    summary: 'How long jobs wait for a runner, and how full each runner pool is, across every repository.',
    panels: [
      {
        name: 'Queue wait',
        text: 'The p50 and p95 wait for a runner per runner label, next to how long the jobs then ran.',
      },
      { name: 'Queue wait by repository', text: 'The same wait per repository, slowest first.' },
      {
        name: 'Runner saturation',
        text: 'Peak running and waiting jobs over the range per label, and the busy and online self-hosted runners when the token can list them.',
      },
    ],
  },
  local: {
    title: 'Local runs',
    summary: 'Commands you ran on this machine with mitoshi run.',
    panels: [
      {
        name: 'One panel per directory',
        text: 'Each is a repository named local/<name> with the same step timings, runner samples and better or worse as a GitHub run.',
      },
    ],
    reading: 'Nothing leaves 127.0.0.1. Runs are kept in ~/.local/state/mitoshi unless you pass --store.',
  },
  cost: {
    title: 'CI cost',
    summary:
      'Billable minutes and cost of the completed runs in the time range, from the price table in Settings. It reports spend; it does not claim any saving.',
    panels: [
      {
        name: 'Tiles',
        text: 'Total cost split into hosted and self-hosted, jobs priced, billable minutes (each job rounded up to a whole minute, times the multiplier of its runner class) and self-hosted usage.',
      },
      {
        name: 'By repository, workflow and runner class',
        text: 'The same numbers rolled up three ways, costliest first. Self-hosted minutes have their own column and runner class.',
      },
      {
        name: 'Top cost drivers',
        text: 'The jobs that spend the most, with matrix expansions counted as one job.',
      },
      { name: 'Daily trend', text: 'Cost and billable minutes per UTC day of the runs counted.' },
    ],
    reading:
      'Numbers come from the newest completed runs of the range, so a note under the panels says when the scan was cut. Money is exact to a millionth of a dollar and rounds only on screen.',
  },
  alerting: {
    title: 'Alerting',
    summary: 'The detector rules, where findings are sent and the limits that raise them.',
    panels: [
      { name: 'Rules', text: 'Each rule with its severity and the limit that raises it.' },
      { name: 'Sinks', text: 'Each sink with the host of its URL only; secrets are never shown.' },
      { name: 'Thresholds', text: 'The limits a run is compared against before a finding is raised.' },
    ],
  },
  access: {
    title: 'Access',
    summary: 'Who may read which repository (team server, administrators).',
    panels: [
      { name: 'Roles', text: 'The roles the policy defines.' },
      {
        name: 'Rules',
        text: 'Which role may do what on which repository. Without a rule every request is denied.',
      },
    ],
  },
  audit: {
    title: 'Audit log',
    summary: 'Who read what and who signed in (team server, administrators).',
    panels: [
      { name: 'Events', text: 'Decisions and sign-ins, newest first. Search by text or pick a kind.' },
    ],
  },
  settings: {
    title: 'Settings',
    summary:
      'How this server is configured and what it reports about itself, in four tabs: General, Detection, Connections and, for administrators, Security. A switch at the end of the tabs moves between the pages of the open one.',
    panels: [
      { name: 'Session', text: 'Your mode, user, GitHub link and whether the sampler is on.' },
      { name: 'Followed repositories', text: 'The repositories this server polls or receives webhooks for.' },
      {
        name: 'Detector thresholds',
        text: 'The limits a run is compared against before a finding is raised.',
      },
      {
        name: 'Assistant',
        text: "Administrators only, and only when the operator turned the assistant on: the operator ceiling, and this organization's opt-in, model, data classes, budgets and retention.",
      },
    ],
  },
  policy: {
    title: 'Policy',
    summary: 'The access policy of this server: roles and the rules that grant them.',
    panels: [
      {
        name: 'Rules',
        text: 'Which role may do what on which repository. Without a rule every request is denied.',
      },
    ],
  },
  compliance: {
    title: 'Compliance',
    summary: 'The controls that apply to this server and whether each one holds.',
    panels: [{ name: 'Controls', text: 'Each control with its current status and the evidence behind it.' }],
  },
  integrations: {
    title: 'Integrations',
    summary: 'The outside services this server talks to and their health.',
    panels: [
      {
        name: 'Services',
        text: 'One card per integration with its status and one key number. Select a card to open its details, setup snippets and settings.',
      },
    ],
  },
  login: {
    title: 'Sign in',
    summary: 'Sign in with a provider configured on this server.',
    panels: [
      { name: 'Providers', text: 'Each button starts the sign-in of one configured identity provider.' },
    ],
  },
  setup: {
    title: 'Set up Mitoshi',
    summary: 'Create the GitHub App that signs people in, in three steps, from the link the server printed.',
    panels: [
      { name: 'Owner', text: 'The organization or personal account that owns the GitHub App.' },
      {
        name: 'Create the GitHub App',
        text: 'Sends GitHub a ready-made app request that you approve there; the app key is stored on the server and never shown.',
      },
      { name: 'Finish', text: 'Install the app, restart the server, then check again and sign in.' },
    ],
  },
}
