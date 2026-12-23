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
      return route.tab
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
        name: 'Trends',
        text: 'Runs by result, failure rate, run duration and queue wait over the range. The duration line is the median and its band reaches up to the 95th percentile.',
      },
      {
        name: 'Health',
        text: 'The repositories that need a look, what is failing first, beside the ones that are both slow and fragile and the slowest workflows.',
      },
      {
        name: 'Breakdown',
        text: 'How the runs ended, workflow by workflow, how long they take and when they start. The last one is there for a range of at least one week with 50 runs or more.',
      },
      {
        name: 'Dashboard',
        text: 'The panels set under dashboard.panels in the configuration.',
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
        text: 'Each cause cut out of the logs, once, with the runs, branches and pull requests it hits. Open one for its log lines, what to do next and the runs it failed. Switch to Runs for the list of failed runs.',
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
      {
        name: 'Lines',
        text: 'All that match over time, errors apart, and under it the newest lines. Repeated joins the loaded lines that say the same thing, whatever their numbers, times and ids. Choose a line to read it whole, with its job and its step.',
      },
      {
        name: 'Fields',
        text: 'The most frequent values of each field, the repository among them. Tick one to add it to the query, tick it again to take it out. A line you open stands here until you close it.',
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
        name: 'Pipeline, Canvas',
        text: 'Every job as a box, with lines to the jobs it waits for. The strip in a box is its steps, each as wide as the time it took. A matrix is one box. Drag to move, zoom with Ctrl and the wheel, and click a step to open its log.',
      },
      {
        name: 'Pipeline, Timeline',
        text: 'The jobs on one time axis, with the longest path marked and the time each one waited for a runner. Zoom out, or press 0, until every row is on the screen; zoom in down to single seconds and the names of the steps. Open a matrix to see its jobs and a job to see its steps.',
      },
      {
        name: 'Jobs, List',
        text: 'Steps with duration, share of the job, trend against history and, with the sampler, the footprint of each step.',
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
    title: 'Test speed',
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
    title: 'Test results',
    summary:
      'How the test suites of the followed repositories did over the time range, in every stack, read from the reports their runs upload. The filters hold for every section and are in the address.',
    panels: [
      {
        name: 'Overview',
        text: 'Runs and tests by result, the duration of a run, how many fail or are flaky, and the size of the suite. A column opens its runs. The rankings under them show the first five of each list.',
      },
      {
        name: 'Suites',
        text: 'What one stack runs in one repository, the ones with most failing runs first. A suite opens its own overview.',
      },
      {
        name: 'Runs',
        text: 'Each run with its results. Open one to see what broke. With one repository picked, Badge gives the Markdown that shows its newest result in a README.',
      },
      {
        name: 'Files',
        text: 'Files by p95, or packages and classes when the chosen stack has those. A file opens its tests.',
      },
      {
        name: 'Tests',
        text: 'Those that fail most, the flaky ones and the slowest. A flaky test has one of two signs, counted apart: passed on a retry of the same run, or failed and passed in separate runs of one commit. It is flaky often from 20% of its runs, sometimes from 5%, else rarely. A test opens its history.',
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
  interface: {
    title: 'Interface',
    summary:
      'Which controls of the interface the browser tests use and which accessibility problems the pages have, over the time range and read from files that the tests leave as artifacts.',
    panels: [
      {
        name: 'Controls in use',
        text: 'The share of the links, buttons and fields in front of the tests that at least one test used, one line for each workflow.',
      },
      {
        name: 'Newest runs',
        text: 'The share of the newest run of each workflow and how it moved since the first run of the time range. A row opens that run.',
      },
      {
        name: 'Least covered views',
        text: 'The views of the newest runs whose controls the tests use least. A row opens the map of the view.',
      },
      {
        name: 'Recurring problems',
        text: 'Accessibility rules by the share of the runs in which they found something.',
      },
    ],
    reading:
      'A workflow is listed when its tests leave an interface file or the result of axe or pa11y. A run that misses a part is used only on a day without a whole one.',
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
    summary: 'Whether it can merge, what stands in the way and what its checks took.',
    panels: [
      {
        name: 'Checks, Review, Branch and Tests',
        text: 'What decides about the merge, one state for each. Checks opens the pipeline, Tests the tests.',
      },
      {
        name: 'Wall time to Time to green',
        text: 'What the runs of the latest commit took, and how long the pull request took until every check had passed.',
      },
      {
        name: 'Checks',
        text: 'Every check by workflow, the failed ones first with the lines of the log that say why. A job opens in the pipeline.',
      },
      {
        name: 'Details',
        text: 'Its labels, size and age, the reviewers, the issues it closes and the description.',
      },
      {
        name: 'Pipeline, Tests and Files',
        text: 'The runs of the branch commit by commit, what the latest commit did to the tests, and the diff.',
      },
    ],
    reading: 'A required check that fails blocks the merge. Any other check only warns.',
  },
  'repo-insights': {
    title: 'Insights',
    summary: 'What to fix first in this repository, ranked by the time it costs.',
    panels: [
      {
        name: 'By impact',
        text: 'Every insight of the runs in the range, the one that costs most time first. Choose one to open it beside the list: what happened, why it matters, a fix to copy and the numbers behind it.',
      },
      {
        name: 'Tests',
        text: 'The slowest tests, the ones that fail most and the flakiest ones, from the test reports of the runs. Choose a column to sort by it.',
      },
      {
        name: 'Runs analysed',
        text: 'Reading a run costs a few GitHub requests, so runs nobody opened are read only when you ask, ten at a time.',
      },
    ],
    reading:
      'A saving is an estimate of what you would recover, not a measurement. Fix the critical and high ones first.',
  },
  'repo-failures': {
    title: 'Failures',
    summary: 'Why this repository fails, read from the logs of its failed runs.',
    panels: [
      {
        name: 'Causes',
        text: 'Each cause cut out of the logs, once, with how many runs it failed. Choose one to open it beside the list: its log lines, what to do next and the runs it failed.',
      },
      {
        name: 'Runs',
        text: 'The failed runs, the newest first, each with why it failed.',
      },
      {
        name: 'Runs read',
        text: 'Reading the logs of a failed run costs a few GitHub requests. The open one is read by itself, the others only when you ask, ten at a time.',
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
      {
        name: 'Lines',
        text: 'All that match over time, errors apart, and under it the newest lines. Repeated joins the loaded lines that say the same thing, whatever their numbers, times and ids. Choose a line to read it whole, with its job and its step.',
      },
      {
        name: 'Fields',
        text: 'The most frequent values of each field. Tick one to add it to the query, tick it again to take it out. A line you open stands here until you close it.',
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
  trends: {
    title: 'Trends',
    summary:
      'How long the workflows of every repository take, how often they succeed, what they changed against the period before, and since when.',
    panels: [
      {
        name: 'Duration',
        text: 'The median duration of the runs that succeeded with a band up to the 95th percentile. A mark on the axis is a day a workflow changed its pace.',
      },
      {
        name: 'Runs by result and success rate',
        text: 'How the runs of each interval ended, and the share that succeeded over the newest runs up to it.',
      },
      {
        name: 'Since when',
        text: 'Workflows that became slower or faster and stayed so, with the first run after the change. A change is named only when it is larger than the noise of the workflow.',
      },
      {
        name: 'Against the period before',
        text: 'Every workflow with its duration, success rate and runs next to those of the period of the same length before this one.',
      },
    ],
    reading:
      'Choose a repository or a workflow to narrow the page. A single slow day is not a change: at least five runs on each side of the step must differ.',
  },
  queue: {
    title: 'Queue time',
    summary: 'How long jobs wait for a runner, and how full each runner pool is, across every repository.',
    panels: [
      {
        name: 'Job wait by runner label',
        text: 'The p50 and p95 wait for a runner per runner label, next to how long the jobs then ran.',
      },
      { name: 'Queue wait by repository', text: 'The same wait per repository, slowest first.' },
      {
        name: 'Wait by weekday and hour',
        text: 'When jobs wait, in the time zone of the display settings. Choose the 95th percentile, the median or the number of jobs.',
      },
      {
        name: 'Running and waiting',
        text: 'The jobs of one label at work and in line over the range, with the known limit as a dashed line.',
      },
      {
        name: 'Runners for a target',
        text: 'How many runners would have kept the 95th percentile of the wait under the time you choose, replayed from the jobs that ran.',
      },
      {
        name: 'Concurrency and runner capacity',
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
      'What the completed runs of the range cost by day, what the month will cost, and what was paid for nothing, from the price table in Settings.',
    panels: [
      {
        name: 'This month',
        text: 'What was spent since the first of the month and the forecast for its end, with the range it will most likely fall in.',
      },
      {
        name: 'Cost by day',
        text: 'Each day stacked by repository, workflow or runner class. The parts keep their colour when you filter.',
      },
      {
        name: 'Budgets',
        text: 'The monthly budget of the organization and of single repositories, with how much of each is spent and expected. Administrators set them here.',
      },
      {
        name: 'Money lost',
        text: 'Reruns, cancelled runs and the rounding of every job up to a full minute.',
      },
      {
        name: 'By repository and costliest jobs',
        text: 'Every repository, workflow or runner class with its jobs, billed minutes and share, and the jobs that cost the most.',
      },
    ],
    reading:
      'The jobs of a sample of the runs are read and the rest count as the runs of their workflow that were read; the line under the page says how many. Money is exact to a millionth of a dollar and rounds only on screen.',
  },
  delivery: {
    title: 'Delivery',
    summary:
      'How often you deploy, how long a change takes to reach its users, how often a deploy fails and how long it takes to recover.',
    panels: [
      {
        name: 'The four figures',
        text: 'Each one opens the list of deploys or changes it was counted from. A figure with nothing to count reads n/a, never zero.',
      },
      {
        name: 'What counts as a deploy',
        text: 'A GitHub environment, a workflow or a branch. The page says which one it uses for each repository, and you can name another.',
      },
      {
        name: 'Deploys and lead time',
        text: 'Good and failed deploys by day, and the median lead time of the changes they carried.',
      },
    ],
    reading:
      'The four figures describe a system, not a person. Compare a repository with its own past, not with another one that ships differently.',
  },
  tuning: {
    title: 'Tuning',
    summary: 'Where the runner time goes and which change to a workflow is worth making next.',
    panels: [
      {
        name: 'What to change next',
        text: 'A map of the runner time beside the changes worth making, ranked by the waiting they save, each with how it was estimated, how sure it is and the YAML to paste.',
      },
      {
        name: 'What if',
        text: 'A model of one workflow, checked against its own runs. Change the machines, the runner, the cache, a dependency or a step and read the new wall time, critical path and cost.',
      },
      {
        name: 'Runner sizes',
        text: 'The processor and memory each job used, the runner it has and the smallest one that fits.',
      },
      {
        name: 'Caches and storage',
        text: 'How close each repository is to losing caches, the keys no run restored, whether a cache pays, and the artifacts by size.',
      },
      {
        name: 'Waste',
        text: 'Runs overtaken by a newer commit, retries, full runs for documentation, steps repeated in many jobs and time spent getting ready.',
      },
    ],
    reading:
      'Every saving is an estimate against today, so two changes together can save less than their sum. Nothing is changed for you: copy the YAML and open a pull request.',
  },
  alerting: {
    title: 'Alerting',
    summary:
      'What raises a finding, where it is sent, and what both did lately. A change is in force at once.',
    panels: [
      {
        name: 'Rules',
        text: 'Your rules, the ones of extensions and the built-in detectors, each with a switch and how many of the last runs it flags.',
      },
      {
        name: 'Sinks',
        text: 'Each sink with the host of its address only, what it sent last, and a test message. Secrets are never shown.',
      },
      {
        name: 'Lately',
        text: 'The rules that fired in the last runs, and the messages that were sent or failed.',
      },
    ],
  },
  access: {
    title: 'Access',
    summary: 'Who is signed in, who gets which role, and the accounts and tokens of machines.',
    panels: [
      {
        name: 'Signed in now',
        text: 'Every person with their role and the line it came from. A sign-out ends all of their sessions at once.',
      },
      {
        name: 'Who may read what',
        text: 'Each line gives a role to a team, an organization, a group or an email domain. GitHub and the policy still have to agree.',
      },
      {
        name: 'Check a person',
        text: 'The role somebody would get and what they may do in a repository, before they ever sign in.',
      },
      {
        name: 'Service accounts',
        text: 'A name for a script or a robot, with a role and tokens of its own. Its tokens never do more than the role.',
      },
      {
        name: 'Erase',
        text: 'Counts what is kept about a person, a repository or an organization, and deletes it once you typed its name.',
      },
    ],
  },
  audit: {
    title: 'Audit log',
    summary: 'Who did what on this server, day by day, for administrators and auditors.',
    panels: [
      {
        name: 'Events',
        text: 'One sentence for each thing that was done, the newest first. The same thing done again within ten minutes stands on one line. A line opens on the person, the action, the target and the hash, each with a button that copies it.',
      },
      {
        name: 'Filter',
        text: 'By who did it, what they did, to which repository or setting, the answer and the days. Reading the log is an event too, so it waits for Show.',
      },
      {
        name: 'Nothing was changed',
        text: 'Every entry holds the hash of the one before it. The foot says whether they still fit together, and downloads what the filter shows.',
      },
    ],
  },
  settings: {
    title: 'Settings',
    summary:
      'What this server reads, looks for and is connected to, and how this browser shows it. Find a setting looks through all of it and opens the right section.',
    panels: [
      {
        name: 'Saving',
        text: 'A switch works at once. A number or a text waits for Save at the foot of its section, and stays there while you look at another one.',
      },
      {
        name: 'Signing in',
        text: 'On your own machine there is no account and no password. When the server may act on GitHub, it opens your browser once with a link that works one time, and this browser stays signed in for 30 days. A sign-in page exists only when a company connects its own provider to a team server.',
      },
      {
        name: 'Detectors',
        text: 'What Mitoshi looks for in every run, with a switch and the numbers from which it speaks up. A strip shows what a number would say about the last runs before you save it.',
      },
      {
        name: 'Security',
        text: 'Only on a team server, and only for its administrators: who may read what, the rules, the audit log and what this build is made of.',
      },
      {
        name: 'Assistant',
        text: "Administrators only, and only when the operator turned the assistant on: the operator ceiling, and this organization's opt-in, model, data classes, budgets and retention.",
      },
    ],
  },
  policy: {
    title: 'Policy',
    summary: 'The rules this server decides by. They stand in its policy file and are read here.',
    panels: [
      {
        name: 'Ask the policy',
        text: 'What it would answer for a person and a repository, also made up ones, and which rule decides.',
      },
      {
        name: 'Rules',
        text: 'Who may do what, and where. A rule that refuses wins over all that allow, and what no rule allows is refused.',
      },
      { name: 'Roles', text: 'What each role may do, and which groups of the sign-in provider give it.' },
    ],
  },
  compliance: {
    title: 'Compliance',
    summary: 'What this server was built from, for a person who has to approve it.',
    panels: [
      {
        name: 'This build',
        text: 'Its version, its commit and whether a signed statement says how it was built.',
      },
      {
        name: 'What is inside',
        text: 'The list of parts (SBOM) a release carries, their licences, and every library with its version.',
      },
      { name: 'Check it yourself', text: 'The documents a reviewer asks for, and how to verify a release.' },
    ],
  },
  integrations: {
    title: 'Integrations',
    summary: 'What is connected to this server, and how it learns that a run moved.',
    panels: [
      {
        name: 'AI clients',
        text: 'Choose your coding agent and copy what connects it. It can read runs, findings and fix prompts, and change nothing.',
      },
      {
        name: 'GitHub',
        text: 'The App of a team server, and the events GitHub sends. With events a run shows at once and costs no requests.',
      },
      {
        name: 'How each repository is read',
        text: 'By events or by asking GitHub, with the requests it uses in an hour. The ones with a trouble stand first.',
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
