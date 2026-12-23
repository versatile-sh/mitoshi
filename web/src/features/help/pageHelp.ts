import type { TuningTab } from '../../app/performance'
import {
  isSettingsSection,
  type AlertingTab,
  type RepoTab,
  type Route,
  type SettingsSection,
  type SettingsTab,
} from '../../app/route'
import { tabHelp } from './tabHelp'

export type TourId = 'home' | 'run'

export type PageHelp = {
  title: string
  summary: string
  panels: { name: string; text: string }[]
  reading?: string
  tour?: TourId
}

/** The tabs of Alerting, and the sections of Settings that are no pages of their own. */
export type HelpTab = `alerting-${AlertingTab}` | `settings-${Exclude<SettingsTab, SettingsSection>}`

export type HelpKey =
  | Exclude<Route['name'], 'repo' | 'pick' | 'rules' | 'sinks' | 'alerting' | 'settings'>
  | SettingsSection
  | HelpTab
  | `tuning-${Exclude<TuningTab, 'next'>}`
  | `repo-${RepoTab}`
  | 'insights'
  | 'logs'

/** The help entry that explains a route; each tab of a repository, of Performance, of Alerting and of Settings has its own. */
export const helpKeyOf = (route: Route): HelpKey => {
  switch (route.name) {
    case 'repo':
      return `repo-${route.tab}`
    case 'runs':
      return route.repo ? 'repo-runs' : 'runs'
    case 'pick':
      return route.tab
    case 'prs':
      return route.repo ? 'repo-prs' : 'prs'
    case 'tuning':
      return route.tab && route.tab !== 'next' ? `tuning-${route.tab}` : 'tuning'
    case 'alerting':
      return `alerting-${route.tab ?? 'rules'}`
    case 'rules':
      return 'alerting-rules'
    case 'sinks':
      return 'alerting-sinks'
    case 'settings': {
      const { tab = 'general' } = route
      return isSettingsSection(tab) ? tab : `settings-${tab}`
    }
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
        text: 'How many runs there were and how many failed, how long one usually takes (the median: half of them took less), how long jobs waited for a machine and what it all cost; then how the default branch does and what runs now.',
      },
      {
        name: 'Needs attention',
        text: 'One row for each workflow and branch that is still failing, with how many runs failed in a row and since when; then what has passed since.',
      },
      {
        name: 'Trends',
        text: 'How the runs ended, the share that failed, how long they took and how long they waited. Each of the three workflows that ran most has a line for its usual duration (the median); where there is only one workflow, a band above its line ends where the slowest 5% begin.',
      },
      {
        name: 'Health',
        text: 'The repositories that need a look, the failing ones first, beside the ones that are slow and fail often, and the slowest workflows.',
      },
      {
        name: 'Breakdown',
        text: 'How the runs ended, workflow by workflow, how long they take and when they start. The last one is there for a range of at least one week with 50 runs or more.',
      },
      {
        name: 'Dashboard',
        text: 'A page of panels that you put together. Edit adds, moves and removes them, and Save keeps it.',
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
        text: 'Repositories that are failing, that need attention and that get slower, and the failure rate: how many of the runs that passed or failed did fail. Choose a tile to list its repositories.',
      },
      {
        name: 'Health',
        text: 'Health is about the default branch. Failing: the newest finished run of a workflow failed. Needs attention: a run failed in the last 24 hours, or fewer than 80% passed in 7 days. The line under it says which, and names the branch.',
      },
      {
        name: 'Runs, success, duration and trend',
        text: 'The runs of every branch that passed or failed in the time range, the failed ones in red, and how many of them passed. Duration is what the main workflow usually takes (the median), with how much slower or faster its newer runs are; the main one is where most of the run time goes. Trend draws them.',
      },
    ],
  },
  runs: {
    title: 'Runs',
    summary:
      'The workflow runs of every followed repository, updated live: the ones that still run first, then the newest.',
    panels: [
      {
        name: 'Workflow runs',
        text: 'Each with its state, its repository, how long it took and whether that is slower or faster than usual, how many of its jobs are done and what Mitoshi found in it.',
      },
      {
        name: 'To make the list shorter',
        text: 'Choose a state above it, search a title, or pick a repository, a workflow, a branch or a person in the filters at the top.',
      },
      {
        name: 'CI and Local',
        text: 'CI has the runs on GitHub. Local has the commands you ran on this machine with mitoshi run.',
      },
    ],
    reading:
      'Slower or faster compares a run with the middle one of the earlier runs of its workflow (the median). It needs a few finished runs before it says anything.',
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
        text: 'Every insight with its repository. Open one for what happened, what it costs, the numbers behind it and a fix to copy. Narrow the list by severity, detector or what is new; CSV and Copy all for AI take what is shown.',
      },
      {
        name: 'Savings by detector and by repository',
        text: 'Where the time is. Choose a bar to narrow the page to it, choose it again to undo.',
      },
      {
        name: 'Runs that were read',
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
        text: 'All that match over time, errors apart, and under it the newest lines. Repeated joins the loaded lines that say the same thing, whatever their numbers, times and ids. Choose a line to read it among the lines before and after it, with its job and its step.',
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
        text: 'How many runs there were and how many failed, how long one usually takes (the median: half of them took less), how long jobs waited for a machine and what it all cost; then how the default branch does and what runs now.',
      },
      {
        name: 'Recent runs',
        text: 'The newest runs of this repository. Open one to read its jobs and steps.',
      },
      {
        name: 'Needs attention',
        text: 'What failed last: how many runs failed in a row, or since when it passes again.',
      },
    ],
  },
  'repo-runs': {
    title: 'Runs',
    summary: 'The workflow runs of this repository, the newest first, updated live.',
    panels: [
      {
        name: 'Runs',
        text: 'Each with its state, how long it took and whether that is slower or faster than usual, how many of its jobs are done and what Mitoshi found in it. Narrow the list by state, or search a title.',
      },
      {
        name: 'By workflow',
        text: 'The same runs, one workflow at a time, with what starts it and its file.',
      },
    ],
    reading:
      'Slower or faster compares a run with the middle one of the earlier runs of its workflow (the median). It needs a few finished runs before it says anything.',
  },
  run: {
    title: 'Run',
    summary: 'One workflow run with its jobs, steps and findings, updated live while it runs.',
    panels: [
      {
        name: 'Summary',
        text: 'How long the run took, how long its jobs waited, what the machines worked and what that costs; with the sampler, how busy the machines were. Below, the jobs that took the time and what to fix first.',
      },
      {
        name: 'Pipeline, Canvas',
        text: 'Every job as a box, with lines to the jobs it waits for. The strip in a box is its steps, each as wide as the time it took. A job that runs several times side by side (a matrix) is one box; the button with the number of its jobs opens a large one. Drag to move, zoom with Ctrl and the wheel, and click a step to open its log.',
      },
      {
        name: 'Pipeline, Timeline',
        text: 'The jobs on one clock, with the time each one waited for a machine. The chain of jobs that decides when the run ends is marked (the longest path). Zoom out, or press 0, until every row is on the screen; zoom in down to single seconds and the names of the steps. Open a job to see its steps, or a group of jobs to see each one.',
      },
      {
        name: 'Jobs, List',
        text: 'The steps of each job: how long they took, their share of the job, the change against their usual time and, with the sampler, how busy the machine was.',
      },
      {
        name: 'Jobs, Split jobs',
        text: 'Only when a job was split into parts that run side by side, each on a machine of its own (shards): how long each part ran, and how much sooner the job would end with an even split.',
      },
      {
        name: 'Jobs, Workflow file',
        text: 'The file that told GitHub what to run, as it was at the commit of this run.',
      },
      {
        name: 'Failures',
        text: 'Failures cut out of the job logs, with a hint to reproduce each, and the raw log.',
      },
      {
        name: 'Insights',
        text: 'What Mitoshi noticed, the worst first. Choose one to see its figures, what they are compared with and what to do about it.',
      },
      {
        name: 'Tests',
        text: 'The browser and unit tests of the run. It opens on what broke: one entry per cause, with the tests it hit and if the failure is new. Open a test for its attempts, error, steps, screenshots, video and trace; j and k go to the next and the previous failure.',
      },
      {
        name: 'Compare',
        text: 'Only when the run was run again, behind Compare in its head: which jobs passed in one of the two attempts alone, and how much longer or shorter each one took. The code is the same in both.',
      },
      {
        name: 'Artifacts',
        text: 'The files that the run kept, such as a build or a report. Each one downloads from GitHub.',
      },
    ],
    reading:
      'Duration runs from the first job being queued to the last one ending. Machine time adds every job, so it is larger when jobs run side by side. Each insight states where the run is now, where it could be (ideal) and the action to take.',
    tour: 'run',
  },
  prs: {
    title: 'Pull requests',
    summary: 'What every open pull request of the followed repositories waits for.',
    panels: [
      {
        name: 'Figures',
        text: 'How many need a fix, still run their checks, need a review or wait only for the merge, and the oldest of each. Select a figure to list those.',
      },
      {
        name: 'Open pull requests',
        text: 'Each with what it needs next and why, how its checks went and since when it is open. Filter by state or author, search a title or a branch, and sort by the head of a column.',
      },
    ],
    reading:
      'A failed check, a change request and a conflict all wait for the author, so they share one state. A repository that fails to load is named above the list; the others still show.',
  },
  flaky: {
    title: 'Flaky tests',
    summary:
      'Tests of every followed repository that failed and passed on the same commit, the flakiest first.',
    panels: [
      {
        name: 'Flaky tests',
        text: 'How often is the share of the commits a test ran on where it both failed and passed. A test opens beside the list with its runs by commit; quarantine it there, with a reason.',
      },
      {
        name: 'Quarantined',
        text: 'Tests an admin set aside. Their failures show apart in the diagnosis and raise no finding or alert.',
      },
    ],
    reading:
      'The ranking reads the test reports of recent runs, so a repository that uploads none shows nothing. Quarantine hides a failure from alerts, it does not fix the test.',
  },
  profile: {
    title: 'Test speed',
    summary:
      'Which tests of the followed repositories take longest, vary most, got slower or fail, and how the test time splits across packages.',
    panels: [
      {
        name: 'Slowest',
        text: 'By the time that the slowest 5% of its runs reach. A test opens beside the list, with its time in every run.',
      },
      {
        name: 'Vary most',
        text: 'The tests whose time changes most from run to run, among those seen in three runs or more.',
      },
      {
        name: 'Got slower',
        text: 'The newest run of a test against the usual time of its earlier runs, from half as long again and at least 50 ms.',
      },
      {
        name: 'Fail most',
        text: 'The tests that failed in these runs, the most failures first.',
      },
      {
        name: 'Packages',
        text: 'The part of the measured test time that each package took.',
      },
    ],
    reading:
      'The times come from the test results that a run sends while it runs, so a repository whose workflows send none shows nothing here. The page then has the two steps that send them, for each test stack.',
  },
  e2e: {
    title: 'Test results',
    summary:
      'How the test suites of the followed repositories did over the time range, in every stack, read from the reports their runs upload. The filters hold for every section and are in the address.',
    panels: [
      {
        name: 'Overview',
        text: 'How many tests fail and are flaky, how many runs were clean and how long one takes. Then the tests that need a look, the errors that come most and one chart over time, whose columns open their runs.',
      },
      {
        name: 'Suites',
        text: 'What one stack runs in one repository, the ones with most failing runs first. A suite opens its own overview.',
      },
      {
        name: 'Runs',
        text: 'Each run with its results. Open one to see what broke. With one repository picked, the menu at the end of the tabs has a badge for its README.',
      },
      {
        name: 'Files',
        text: 'Files, or packages and classes when the chosen stack has those, by the time that the slowest 5% of their runs reach. A file opens its tests.',
      },
      {
        name: 'Tests',
        text: 'All of them, or only the failing, the flaky or the slowest ones. A flaky test has one of two signs, counted apart: passed on a retry of the same run, or failed and passed in separate runs of one commit. It is flaky often from 20% of its runs, sometimes from 5%, else rarely. A test opens its history beside the list.',
      },
      {
        name: 'Errors',
        text: 'The errors that cost the most, with how often and in how many tests and runs each one came. A row opens the whole text and the tests that had it beside the list.',
      },
      {
        name: 'Test history',
        text: 'Every past result of one test, the commit where the present failures began and the same test under each project.',
      },
    ],
    reading:
      'A figure marked n/a or not available is one that the report cannot tell; it is never a zero. The JUnit file of either tool has no attempts, steps or pictures: upload the Playwright blob report or the Cypress results for them.',
  },
  interface: {
    title: 'Interface',
    summary:
      'Which controls of the interface the browser tests use and which accessibility problems the pages have, over the time range and read from files that the tests leave as artifacts.',
    panels: [
      {
        name: 'Controls in use',
        text: 'The share of the links, buttons and fields in front of the tests that at least one test used, in the newest run of each workflow. The number with an arrow is the change since the first run of the time range.',
      },
      {
        name: 'Untouched views, Never opened',
        text: 'The views that a test opened without using a control on them, and the views that no test opened though a link leads there.',
      },
      {
        name: 'Least covered',
        text: 'The views with the smallest share of controls in use, or the workflows with the switch of the panel. A view opens on its map and a workflow on its newest run.',
      },
      {
        name: 'Recurring problems',
        text: 'Accessibility rules by the number of runs in which they found something. A rule opens with the elements that have the problem and how to fix it.',
      },
      {
        name: 'Over time',
        text: 'The share of controls in use, or the accessibility problems, by day. One line for each workflow.',
      },
    ],
    reading:
      'A workflow is listed when its tests leave an interface file or the result of axe or pa11y. A run that misses a part is used only on a day without a whole one.',
  },
  'repo-prs': {
    title: 'Pull requests',
    summary: 'Pull requests of one repository, with what each one needs next.',
    panels: [
      {
        name: 'Pull requests',
        text: 'Each with its state and the reason for it, how its checks went and when it was opened. Switch between open and finished ones, search, and sort by the head of a column.',
      },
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
        name: 'Duration, Waiting time, Machine time and Time to green',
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
        text: 'Every insight of the runs in the range, the one that costs most time first. Choose one to open it beside the list: what happened, what it costs, a fix to copy and the numbers behind it.',
      },
      {
        name: 'Tests',
        text: 'The slowest tests, the ones that fail most and the flakiest ones, from the test reports of the runs. Choose a column to sort by it.',
      },
      {
        name: 'Runs that were read',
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
    summary: 'Search the job logs of this repository, by text and by field.',
    panels: [
      {
        name: 'Query bar',
        text: 'Free text plus fields such as repo, workflow, job, step, level and run. Prefix a field with minus to exclude it. Example: job:build -level:info timeout.',
      },
      {
        name: 'Lines',
        text: 'All that match over time, errors apart, and under it the newest lines. Repeated joins the loaded lines that say the same thing, whatever their numbers, times and ids. Choose a line to read it among the lines before and after it, with its job and its step.',
      },
      {
        name: 'Fields',
        text: 'The most frequent values of each field. Tick one to add it to the query, tick it again to take it out. A line you open stands here until you close it.',
      },
    ],
  },
  'repo-workflows': {
    title: 'Workflows',
    summary: 'Every workflow of one repository: how it does, what starts it, its runs and its file.',
    panels: [
      {
        name: 'Workflows',
        text: 'Each with its last run, how often it passed and how long it usually takes (the median) over the time range. One that is switched off says so.',
      },
      {
        name: 'Runs and file',
        text: 'The workflow you choose opens beside the list, with what starts it and when it runs next, in your time zone. File shows its file, with what Mitoshi found beside the job it is about.',
      },
    ],
  },
  'repo-trends': {
    title: 'Trends',
    summary: 'How this repository did over the time range.',
    panels: [
      {
        name: 'Charts',
        text: 'How the runs ended, the share that failed, how long they took and waited, and what they cost. The line of the duration is the usual one (the median), and the band above it ends where the slowest 5% begin.',
      },
      {
        name: 'Workflows',
        text: 'Every workflow with a run in the range, the slowest first, and whether its newer runs are slower than its older ones.',
      },
      {
        name: 'Health',
        text: 'How the default branch did: how many of its runs passed, whether it passes now, and how long it stayed red before the next success.',
      },
      {
        name: 'Jobs, Runners and Queue',
        text: 'The same range by job and by the kind of machine, and how long jobs waited for one.',
      },
    ],
  },
  trends: {
    title: 'Trends',
    summary:
      'How long the workflows of every repository take, how often they pass, and what changed since when.',
    panels: [
      {
        name: 'The four figures',
        text: 'The usual duration, the duration the slowest 5% reach, the success rate and the finished runs, each next to the period before. As on every page, the two durations count the runs that passed or failed at their first attempt.',
      },
      {
        name: 'Over time',
        text: 'The duration, the runs by result or the success rate. A mark over the duration is the moment a workflow changed its pace.',
      },
      {
        name: 'What changed',
        text: 'The workflows that became slower or faster and stayed so, with the first run after the change; and every workflow and repository against its own period before.',
      },
    ],
    reading:
      'Choose a repository or a workflow to narrow the page. A single slow day is not a change: at least five runs on each side of the step must differ.',
  },
  queue: {
    title: 'Queue',
    summary:
      'How long jobs wait for a machine (a runner), when they wait, and how many machines would be enough.',
    panels: [
      {
        name: 'Wait for a runner',
        text: 'Each runner or each repository with its jobs, the usual wait and the wait that the slowest 5% reach, longest first, and how many machines more a runner needs. Choose a runner to read about it.',
      },
      {
        name: 'The runner you chose',
        text: 'How many of its jobs ran and waited over time, and how long the slowest 5% would have waited with fewer or more machines. Pick the wait you accept to read how many machines keep it.',
      },
      {
        name: 'When jobs wait',
        text: 'The wait at each hour of the week, in the time zone of the display settings.',
      },
    ],
    reading:
      'The number of machines is worked out from the jobs of the range, in the order they came. With shorter waits people may start more jobs, so read it as the least you need.',
  },
  local: {
    title: 'Local runs',
    summary: 'Commands you ran on this machine with mitoshi run.',
    panels: [
      {
        name: 'One panel per directory',
        text: 'Each is a repository named local/<name>, with the time of every step, how busy the machine was and whether it was slower or faster than before, like a run on GitHub.',
      },
    ],
    reading: 'Nothing leaves this machine. Runs are kept in ~/.local/state/mitoshi unless you pass --store.',
  },
  cost: {
    title: 'Cost',
    summary:
      'What the finished runs of the range cost, what the month will cost, and what was paid for nothing, at the prices in Settings.',
    panels: [
      {
        name: 'The four figures',
        text: 'The month against its budget, the range, a merged pull request, and the money that bought nothing.',
      },
      {
        name: 'Over time',
        text: 'Each day stacked by what the table below lists, or the month so far with what is expected at its end.',
      },
      {
        name: 'Where money is lost',
        text: 'Jobs that ran again, cancelled runs and the rounding of every job up to a full minute.',
      },
      {
        name: 'Where the money goes',
        text: 'Repositories, workflows, runners or jobs, costliest first, and the budgets. Administrators set the budgets here.',
      },
    ],
    reading:
      'Only some of the runs are read job by job, and the others count like the read runs of their workflow; the line under the table says how many. Money is exact to a millionth of a dollar and rounds only on screen.',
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
        name: 'Deploys and lead time by day',
        text: 'Good and failed deploys, and how long the changes they carried took from the first commit on, the middle one of each day (the median).',
      },
      {
        name: 'Counted from',
        text: 'The repositories with what a deploy is for each of them, and the deploys, the changes and the failures behind the figures.',
      },
      {
        name: 'What counts as a deploy',
        text: 'A GitHub environment, a workflow or a branch. The page says which one it uses for each repository, and you can choose another.',
      },
    ],
    reading:
      'The four figures describe a system, not a person. Compare a repository with its own past, not with another one that ships differently.',
  },
  tuning: {
    title: 'What to change',
    summary: 'Which change to a workflow is worth making first, and where the time of the machines goes.',
    panels: [
      {
        name: 'By waiting saved',
        text: 'The changes worth making, the one that saves most waiting first. A row opens to the YAML to paste, what to check first and how the saving was estimated.',
      },
      {
        name: 'Where the time goes',
        text: 'The time of all machines as a map: the larger a box, the more of it went there. Each workflow is cut by what its steps do, such as tests, builds and installs.',
      },
      {
        name: 'Try a change of your own',
        text: 'Opens a model of one workflow. Change its machines, its cache or a step, and read what a run would take and cost.',
      },
    ],
    reading:
      'Every saving is an estimate against today, so two changes together can save less than their sum. Nothing is changed for you: copy the YAML and open a pull request.',
  },
  'tuning-what-if': {
    title: 'What if',
    summary:
      'What a change to one workflow would do to its time and its cost, tried on a model of its own runs.',
    panels: [
      {
        name: 'Choose a workflow',
        text: 'It can be tried once three of its runs in the range had the same jobs. The list says how far each model is from the time that was measured.',
      },
      {
        name: 'The four figures',
        text: 'How long a run takes, what it costs, how long all machines work together and how many work at once, today and with your changes.',
      },
      {
        name: 'When each job works',
        text: 'One bar for each job. A job of the longest path makes the run longer when it takes longer; the others have room.',
      },
      {
        name: 'Ideas and One job',
        text: 'Ideas are changes that Mitoshi found. One job lets you try your own: its number of machines, its runner, its cache, the jobs it waits for or one of its steps.',
      },
    ],
  },
  'tuning-runners': {
    title: 'Runners',
    summary:
      'The processor and the memory that each job used, whether its machine fits, and the one to move to.',
    panels: [
      {
        name: 'CPU and memory',
        text: 'How busy the processor was, without its busiest 5%, and the most memory in use at any moment. The sampler measures them; a job without it has no answer.',
      },
      {
        name: 'Fit and Move to',
        text: 'Whether the machine is right for the job, too small or larger than it needs, and the smallest one that fits.',
      },
      {
        name: 'Time and 30 days',
        text: 'What the job takes now and on that machine, and what moving changes on the bill of a month.',
      },
    ],
    reading:
      'A machine fits when it leaves a quarter of the memory free and makes the job at most a tenth slower. A larger one is advised only when the processor was full for half of the time.',
  },
  'tuning-storage': {
    title: 'Caches',
    summary: 'What every followed repository keeps in caches and artifacts, and whether it pays.',
    panels: [
      {
        name: 'Cache storage by repository',
        text: 'How full each one is. In a full one GitHub removes the caches that were used longest ago, and the jobs that needed them start from nothing. Open a repository for the rest.',
      },
      {
        name: 'What is kept',
        text: 'Its caches by key, with the ones no run ever restored, and its artifacts by size.',
      },
      {
        name: 'Does the cache pay',
        text: 'The time its jobs spend to restore and save a cache, beside the time their installs take less with it.',
      },
      {
        name: 'What to change',
        text: 'Changes to the workflow files that free storage. Nothing is changed for you.',
      },
    ],
  },
  'tuning-waste': {
    title: 'Waste',
    summary: 'The time that machines worked for nothing, with a run to look at for each reason.',
    panels: [
      {
        name: 'Overtaken',
        text: 'Runs that went on after a newer commit of the same branch had started its own.',
      },
      { name: 'Retries', text: 'Every attempt of a run after the first one.' },
      {
        name: 'Docs only',
        text: 'Full runs for pull requests that changed nothing but documentation.',
      },
      {
        name: 'Repeated',
        text: 'The same step in several jobs of one run: every copy but one.',
      },
      {
        name: 'Preparation',
        text: 'Checkout, tool setup, caches and installs, where they take at least a quarter of the time.',
      },
    ],
    reading:
      'A step can stand in two rows, once as repeated and once as preparation, so the rows do not add up to a total.',
  },
  ...tabHelp,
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
        text: 'Choose your coding agent and copy what connects it. It can read the runs, what Mitoshi found in them and how to fix it, and change nothing.',
      },
      {
        name: 'GitHub',
        text: 'The App of a team server, and the events GitHub sends. With events a run shows at once and costs no requests.',
      },
      {
        name: 'How each repository is read',
        text: 'By events or by asking GitHub, with the requests it used in the last hour. The ones with a trouble stand first.',
      },
    ],
  },
  login: {
    title: 'Sign in',
    summary: 'Sign in with an account you have already. Mitoshi keeps no password.',
    panels: [
      {
        name: 'Providers',
        text: 'Each button opens the sign-in page of one provider, such as GitHub or the one of your company.',
      },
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
  notfound: {
    title: 'No such page',
    summary: 'Nothing stands at this address.',
    panels: [
      {
        name: 'An old link',
        text: 'The page may have another address today. The menu and the search find it by its name.',
      },
      {
        name: 'A repository, a run or a pull request',
        text: 'It may have a new name or be deleted, or you may not read it on GitHub.',
      },
    ],
  },
}
