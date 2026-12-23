import { variableKeys, type VarKey, type Variables } from '../../app/variables'
import type { TabItem } from '../../ui'

export type Shape = 'figure' | 'chart' | 'list'

/** Which code draws a panel; each is one piece that loads when a panel of it is on the board. */
export type Source =
  | 'home'
  | 'trends'
  | 'failures'
  | 'queue'
  | 'cost'
  | 'delivery'
  | 'tests'
  | 'results'
  | 'interface'
  | 'insights'
  | 'tuning'
  | 'extensions'

/** The kind of question a panel answers, which is how the gallery sorts them. */
export type GroupId =
  | 'results'
  | 'failures'
  | 'speed'
  | 'waiting'
  | 'cost'
  | 'delivery'
  | 'tests'
  | 'insights'
  | 'repositories'
  | 'extensions'

/** One panel a board can hold: its name and the question it answers. `draws` is the id its code draws it with when that is another one, `everywhere` marks a panel that compares all repositories, and `titled` one whose own title says more than its name, such as what it shows just now. */
export type PanelInfo = {
  title: string
  asks: string
  shape: Shape
  group: GroupId
  from: Source
  draws?: string
  everywhere?: true
  titled?: true
}

type More = Pick<PanelInfo, 'draws' | 'everywhere' | 'titled'>

const of =
  (shape: Shape) =>
  (from: Source, group: GroupId, title: string, asks: string, more: More = {}): PanelInfo => ({
    title,
    asks,
    shape,
    group,
    from,
    ...more,
  })

const figure = of('figure')
const chart = of('chart')
const list = of('list')

const results = {
  'failure-rate': figure('home', 'results', 'Failure rate', 'What share of the finished runs failed?', {
    draws: 'tile-failure',
  }),
  'run-count': figure('home', 'results', 'Workflow runs', 'How many runs started in the time range?', {
    draws: 'tile-runs',
  }),
  'branch-health': figure('home', 'results', 'Default branch success', 'Is the default branch green?', {
    draws: 'tile-health',
  }),
  'time-to-green': figure('home', 'results', 'Time to green', 'How long does the default branch stay red?', {
    draws: 'tile-green',
  }),
  'failed-today': figure('home', 'results', 'Failed, 24 h', 'How many runs failed in the last day?'),
  'success-week': figure('home', 'results', 'Success rate, 7 d', 'How many runs passed in the last week?'),
  'trends-runs': figure('trends', 'results', 'Finished runs', 'How many runs finished, and how?'),
  'trends-success': figure(
    'trends',
    'results',
    'Success rate, compared',
    'Do more runs pass than in the period before?',
  ),
  'runs-trend': chart('home', 'results', 'Runs by result', 'How did the runs end, day by day?'),
  'failure-trend': chart('home', 'results', 'Failure rate over time', 'Does the failure rate go up or down?'),
  'trends-results': chart(
    'trends',
    'results',
    'Finished runs by result',
    'How many runs finished in each interval, and how?',
  ),
  'trends-success-rate': chart('trends', 'results', 'Success rate over time', 'Does the success rate hold?'),
  attention: list('home', 'results', 'Needs attention', 'What fails now, and since when?'),
  'by-workflow': list('home', 'results', 'Runs by workflow', 'Which workflows fail the most?'),
  'recent-runs': list('home', 'results', 'Recent runs', 'What ran last?'),
} as const satisfies Record<string, PanelInfo>

const failures = {
  'failures-count': figure('failures', 'failures', 'Failed runs', 'How many runs failed?'),
  'failures-red': figure('failures', 'failures', 'Red now', 'Which default branch is red?'),
  'failures-flaky': figure(
    'failures',
    'failures',
    'Flaky failures',
    'How many failures were not the fault of the code?',
  ),
  'failures-over-time': chart(
    'failures',
    'failures',
    'Failed runs over time',
    'When did runs fail, and why?',
  ),
  'failures-most': chart('failures', 'failures', 'What fails most', 'Which workflow or job fails the most?'),
  'failures-causes': list('failures', 'failures', 'Causes of failures', 'Why do the runs fail?', {
    draws: 'fleet-failures',
  }),
} as const satisfies Record<string, PanelInfo>

const speed = {
  duration: figure('home', 'speed', 'Median duration', 'How long does a run usually take?', {
    draws: 'tile-p50',
  }),
  'trends-p50': figure(
    'trends',
    'speed',
    'Median duration, compared',
    'Do runs take longer than in the period before?',
  ),
  'trends-p95': figure('trends', 'speed', 'Slowest 5%', 'How long do the slowest runs take?'),
  'duration-trend': chart('home', 'speed', 'Run duration', 'Do runs get slower?'),
  'trends-duration': chart(
    'trends',
    'speed',
    'Duration over time',
    'When did a workflow get slower or faster?',
  ),
  'duration-spread': chart(
    'home',
    'speed',
    'Run duration distribution',
    'Do a few runs take much longer than the others?',
  ),
  'slow-repos': chart('home', 'speed', 'Slow and fragile', 'Which repositories are slow and fail often?', {
    titled: true,
  }),
  slowest: chart('home', 'speed', 'Slowest workflows', 'Which workflows take the longest?'),
  'trends-changes': list(
    'trends',
    'speed',
    'Slower or faster since',
    'Since which run does a workflow take longer?',
  ),
  'trends-compared': list(
    'trends',
    'speed',
    'Against the period before',
    'Which workflows gained or lost the most time?',
  ),
} as const satisfies Record<string, PanelInfo>

const waiting = {
  wait: figure('home', 'waiting', 'Median queue wait', 'How long do runs wait for a runner?', {
    draws: 'tile-queue',
  }),
  'in-flight': figure('home', 'waiting', 'In flight now', 'What is queued or running right now?', {
    draws: 'tile-flight',
  }),
  'wait-trend': chart('home', 'waiting', 'Queue wait', 'When do runs wait for a runner?'),
  'busy-hours': chart('home', 'waiting', 'When runs start', 'In which hours of the week do most runs start?'),
  'queue-hours': chart(
    'queue',
    'waiting',
    'Wait by weekday and hour',
    'In which hours of the week do jobs wait?',
  ),
  'queue-load': chart('queue', 'waiting', 'Running and waiting', 'How full are the runners?'),
  'queue-mix': chart('queue', 'waiting', 'Jobs by runner label', 'Which runners do the jobs ask for?', {
    draws: 'queue-job-mix',
  }),
  'queue-curve': chart(
    'queue',
    'waiting',
    'Wait with other numbers of runners',
    'What would one runner more or less change?',
    { titled: true },
  ),
  'queue-labels': list('queue', 'waiting', 'Wait by runner label', 'Which runners keep jobs waiting?', {
    draws: 'trends-queue',
  }),
  'queue-repos': list('queue', 'waiting', 'Wait by repository', 'Which repositories wait the longest?', {
    everywhere: true,
  }),
  'queue-capacity': list(
    'queue',
    'waiting',
    'Runner capacity',
    'Are there enough runners when most jobs run?',
    { draws: 'trends-saturation' },
  ),
  'queue-needs': list('queue', 'waiting', 'Runners for a target', 'How many runners does a short wait need?'),
} as const satisfies Record<string, PanelInfo>

const cost = {
  cost: figure('home', 'cost', 'Estimated cost', 'What did the runs cost at list prices?', {
    draws: 'tile-cost',
  }),
  'cost-month': figure('cost', 'cost', 'Cost this month', 'What did this month cost so far?'),
  'cost-total': figure('cost', 'cost', 'Cost of every run', 'What did all runs of the time range cost?'),
  'cost-per-pull': figure('cost', 'cost', 'Cost per pull request', 'What does one merged pull request cost?'),
  'cost-lost': figure('cost', 'cost', 'Money lost', 'How much money bought nothing?'),
  'cost-days': chart('cost', 'cost', 'Cost by day', 'On which days is the money spent?'),
  'cost-forecast': chart('cost', 'cost', 'Cost forecast', 'Where will the month end?', {
    draws: 'cost-month-line',
  }),
  'cost-budgets': list('cost', 'cost', 'Budgets', 'Will the month stay inside its budget?'),
  'cost-repositories': list('cost', 'cost', 'Cost by repository', 'Which repositories cost the most?', {
    draws: 'cost-breakdown',
  }),
  'cost-workflows': list('cost', 'cost', 'Cost by workflow', 'Which workflows cost the most?', {
    draws: 'cost-breakdown',
  }),
  'cost-runners': list('cost', 'cost', 'Cost by runner', 'Which runners cost the most?', {
    draws: 'cost-breakdown',
  }),
  'cost-why-lost': list('cost', 'cost', 'Where money is lost', 'What bought nothing, and why?', {
    draws: 'cost-lost-rows',
  }),
  'cost-jobs': list('cost', 'cost', 'Costliest jobs', 'Which jobs cost the most?'),
} as const satisfies Record<string, PanelInfo>

const delivery = {
  'delivery-frequency': figure('delivery', 'delivery', 'Deploys', 'How often do changes reach their users?'),
  'delivery-lead': figure(
    'delivery',
    'delivery',
    'Lead time for changes',
    'How long does a change take to reach its users?',
  ),
  'delivery-failure': figure(
    'delivery',
    'delivery',
    'Change failure rate',
    'How often does a deploy go wrong?',
  ),
  'delivery-restore': figure(
    'delivery',
    'delivery',
    'Time to restore',
    'How long does it take to recover from a bad deploy?',
  ),
  'delivery-deploys': chart(
    'delivery',
    'delivery',
    'Deploys over time',
    'When were changes deployed, and which deploys failed?',
    { titled: true },
  ),
  'delivery-lead-time': chart(
    'delivery',
    'delivery',
    'Lead time over time',
    'Do changes reach their users faster than before?',
  ),
  'delivery-repositories': list(
    'delivery',
    'delivery',
    'Delivery by repository',
    'How does each repository deliver?',
  ),
  'delivery-list': list(
    'delivery',
    'delivery',
    'Deploys, changes and failures',
    'Which deploys and changes are counted?',
  ),
} as const satisfies Record<string, PanelInfo>

const tests = {
  'results-runs': chart('results', 'tests', 'Test runs by result', 'How many test runs passed?'),
  'results-tests': chart('results', 'tests', 'Tests by result', 'How many tests passed, failed or flaked?'),
  'results-time': chart('results', 'tests', 'Duration of a test run', 'Do the tests get slower?'),
  'results-rates': chart(
    'results',
    'tests',
    'Failing and flaky test runs',
    'What share of the test runs fails or flakes?',
  ),
  'results-size': chart('results', 'tests', 'Tests in a run', 'Does the suite grow?'),
  'flaky-shares': chart(
    'tests',
    'tests',
    'Flaky tests by flip rate',
    'How often do the flaky tests change their result?',
  ),
  'interface-trend': chart(
    'interface',
    'tests',
    'Interface over time',
    'How much of the interface do the tests use?',
    { titled: true },
  ),
  flaky: list('tests', 'tests', 'Flaky tests', 'Which tests both pass and fail on the same commit?'),
  'flaky-quarantined': list('tests', 'tests', 'Quarantined tests', 'Which tests are set aside for now?'),
  'profile-slowest': list('tests', 'tests', 'Slowest tests', 'Which tests take the longest?'),
  'profile-variable': list(
    'tests',
    'tests',
    'Most variable tests',
    'Which tests take a different time in each run?',
  ),
  'profile-regressions': list('tests', 'tests', 'Tests that got slower', 'Which tests got slower lately?'),
  'profile-failing': list('tests', 'tests', 'Most failing tests', 'Which tests fail the most?'),
  'profile-packages': list('tests', 'tests', 'Test time by package', 'Which packages take the test time?'),
  'results-failing': list(
    'results',
    'tests',
    'Failing browser tests',
    'Which browser tests fail in the most runs?',
  ),
  'results-flaky': list(
    'results',
    'tests',
    'Flaky browser tests',
    'Which browser tests pass only on a retry?',
  ),
  'results-slowest': list(
    'results',
    'tests',
    'Slowest browser tests',
    'Which browser tests take the longest?',
  ),
  'results-suites': list('results', 'tests', 'Suites that fail most', 'Which test files fail the most?'),
  'results-errors': list('results', 'tests', 'Most common errors', 'Which errors stop the browser tests?'),
  'interface-newest': list(
    'interface',
    'tests',
    'Interface in the newest runs',
    'What did the last test run of each repository use?',
  ),
  'interface-views': list('interface', 'tests', 'Least covered views', 'Which views need a test the most?'),
  'interface-rules': list(
    'interface',
    'tests',
    'Recurring accessibility problems',
    'Which accessibility problems come back?',
  ),
} as const satisfies Record<string, PanelInfo>

const insights = {
  'insights-time': figure('insights', 'insights', 'Time to win back', 'How much time would the fixes save?'),
  'insights-money': figure(
    'insights',
    'insights',
    'Money to win back',
    'How much money would the fixes save?',
  ),
  'insights-count': figure('insights', 'insights', 'Insights', 'How many things are worth a fix?'),
  'insights-repos': figure(
    'insights',
    'insights',
    'Repositories with insights',
    'How many repositories have something to fix?',
  ),
  'insights-by-detector': chart(
    'insights',
    'insights',
    'Savings by detector',
    'Which kind of fix saves the most time?',
  ),
  'insights-by-repository': chart(
    'insights',
    'insights',
    'Savings by repository',
    'Which repository can save the most time?',
    { everywhere: true },
  ),
  'tuning-time': chart('tuning', 'insights', 'Where the time goes', 'Which jobs take the runner time?'),
  insights: list('insights', 'insights', 'Insights by impact', 'What should be fixed first?', {
    draws: 'fleet-insights',
  }),
  'tuning-next': list('tuning', 'insights', 'What to change next', 'Which change saves the most?'),
  'tuning-waste': list(
    'tuning',
    'insights',
    'Runner time that bought nothing',
    'Which minutes were spent for nothing?',
  ),
  'tuning-runners': list('tuning', 'insights', 'Runner sizes', 'Which jobs would do with a smaller runner?'),
  'tuning-usage': list(
    'tuning',
    'insights',
    'Caches and storage',
    'What do caches and artifacts of each repository take?',
    { everywhere: true },
  ),
} as const satisfies Record<string, PanelInfo>

const repositories = {
  'pr-count': figure('home', 'repositories', 'Pull requests open now', 'How many pull requests are open?'),
  'repo-health': list('home', 'repositories', 'Health by repository', 'Which repositories need a look?'),
  repos: list('home', 'repositories', 'Repositories', 'How does each repository do?'),
  'open-prs': list(
    'home',
    'repositories',
    'Open pull requests',
    'Which pull requests wait for checks or a review?',
  ),
} as const satisfies Record<string, PanelInfo>

const catalog = {
  ...results,
  ...failures,
  ...speed,
  ...waiting,
  ...cost,
  ...delivery,
  ...tests,
  ...insights,
  ...repositories,
}

export type PanelId = keyof typeof catalog

/** Every panel of Mitoshi by its id, the name it is stored and configured with. */
export const panels: Readonly<Record<PanelId, PanelInfo>> = catalog

/** The groups of the gallery in their order; the last one is there only when an extension adds a panel. */
export const groups: TabItem<GroupId>[] = [
  { value: 'results', label: 'Results' },
  { value: 'failures', label: 'Failures' },
  { value: 'speed', label: 'Speed' },
  { value: 'waiting', label: 'Waiting' },
  { value: 'cost', label: 'Cost' },
  { value: 'delivery', label: 'Delivery' },
  { value: 'tests', label: 'Tests' },
  { value: 'insights', label: 'Insights' },
  { value: 'repositories', label: 'Repositories' },
  { value: 'extensions', label: 'Extensions' },
]

const follows: Partial<Record<Source, readonly VarKey[]>> = {
  home: variableKeys,
  failures: variableKeys,
  insights: ['repo', 'workflow'],
}

/** The filters that are set and that a panel cannot follow, so that nobody takes its figures for the filtered ones. */
export const leftOutOf = ({ from, everywhere }: PanelInfo, v: Variables): VarKey[] => {
  const followed = follows[from]
  return variableKeys.filter((key) => {
    if (v[key].length === 0 || (key === 'repo' && everywhere)) return false
    if (followed) return !followed.includes(key)
    if (key === 'repo') return v.repo.length > 1
    return !(from === 'trends' && key === 'workflow' && v.repo.length === 1 && v.workflow.length === 1)
  })
}
