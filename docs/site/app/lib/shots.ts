import type { ShotId } from '@/lib/shot-files';
import type { docRoutes } from '../../src/nav';

type Route = keyof typeof docRoutes;

export type ShotCopy = { title: string; alt: string; caption: string };

/** The bar title, the text alternative and the caption of every product image. */
export const shotCopy: Record<ShotId, ShotCopy> = {
  overview: {
    title: 'Repository overview · versatile-sh/vtc',
    alt: 'Mitoshi repository overview for versatile-sh/vtc, in demo data. Fourteen runs in the last 24 hours, a failure rate of 27 percent shown in amber, a median duration of 32 minutes 6 seconds, a default branch at 100 percent in green, a list of recent runs with passed and failed ones, and a Needs attention panel with three failed runs.',
    caption: 'One repository: the failure rate, the median duration, the state of the default branch and the runs that need a look.',
  },
  pipeline: {
    title: 'Run timeline · 28 jobs',
    alt: 'Timeline of one run: 28 jobs over 30 minutes 54 seconds, each job on its own row with its queue time. Most jobs end within a few minutes, while two portability matrix jobs run for 13 and 30 minutes, flagged at 2.70 and 2.16 times their group mean.',
    caption: 'Every job on one timeline, with its queue time beside it.',
  },
  insights: {
    title: 'Insights of one run',
    alt: 'Insights of one run: macOS shards are unbalanced, marked high impact and high confidence. The slowest shard takes 19 minutes 40 seconds in red against an even split of 3 minutes 16 seconds in green, with an estimated saving of about 16 minutes per run, and the change to try first.',
    caption: 'The slowest shard against an even split, with the estimated saving and the change to try first.',
  },
  failures: {
    title: 'Failures · versatile-sh/vtc',
    alt: 'Failures of versatile-sh/vtc: three recent failed runs with their duration change and severity, beside a diagnosis panel that groups the causes as runner, lint, test and flaky, each with a hint and the runs it appeared in.',
    caption: 'Failed runs grouped by cause, with a hint and the runs where the same failure appeared.',
  },
  trends: {
    title: 'Trends · versatile-sh/vtc',
    alt: 'Trends of versatile-sh/vtc over 24 hours: tiles for 14 runs, a failure rate of 27 percent in amber, a median duration of 32 minutes 6 seconds, a default branch at 100 percent in green and one run in flight, above a chart of runs per interval.',
    caption: 'The figures that move over a range, with a chart under them.',
  },
  logs: {
    title: 'Logs explorer · versatile-sh/vtc',
    alt: 'Logs explorer with the query timeout level:error job:test -step:install. A bar chart of 189 matching lines over time with 5 errors in red, a fields panel with counts by repository and workflow, and a list of lines labelled error, warn and info.',
    caption: 'One query over the log lines the portal holds.',
  },
  alerting: {
    title: 'Alerting rules · demo workspace',
    alt: 'Alerting rules of the demo workspace: 12 rules grouped as duration, sharding, cache, resources, failures, operations and your own. The critical path, queue wait and regression rules are each marked active in green, with a note that rules are set in mitoshi.yaml and shown read-only.',
    caption: 'The rules that turn a run into a finding, set in the configuration file.',
  },
  shards: {
    title: 'Shards of one run · portability',
    alt: 'Shard view of two matrix groups. For portability on macos-15-intel the slowest shard runs 30 minutes 29 seconds in red against an even split of 14 minutes 5 seconds, and the group is marked unbalanced. The windows-latest group is unbalanced too, at 2.70 times the average.',
    caption: 'The shard view of a real run in the portal: the slowest shard drawn against the even split, and the time a balanced split would save per run.',
  },
  runner: {
    title: 'Run summary · runner resources',
    alt: 'Summary of one run: wall time 20 minutes 40 seconds with a sparkline, queue 57 minutes 30 seconds in red, runner time 2 hours 1 minute, billed 3.39 dollars. Runner resources: CPU 65 percent and memory peak 14 GB in red, disk I/O wait 3.3 percent in green, pressure 36 percent.',
    caption: 'What the sampler adds in the portal: CPU, memory, disk wait and pressure, beside wall time, queue and cost.',
  },
  compliance: {
    title: 'Settings · Compliance',
    alt: 'Compliance page of the team server, with the settings tabs from General to Compliance. A Build card lists version, commit, Go version and provenance marked not declared, and an SBOM card lists the CycloneDX 1.5 format, 42 components and their licences.',
    caption: 'The Compliance page of the team server: build, SBOM and dependency policy to verify. It says what it is: evidence to verify, not a certification.',
  },
};

export type GalleryStop = { id: ShotId; label: string; question: string; text: string; link: { label: string; to: Route } };

const stops = [
  { id: 'insights', label: 'Insights', question: 'What should I fix first?', text: 'Each finding puts the slowest shard next to an even split, estimates the time and cost it wastes per run, and names the change to try first. Savings are estimates.', link: { label: 'How findings are made', to: 'diagnosis' } },
  { id: 'pipeline', label: 'Pipeline', question: 'Where did the 30 minutes go?', text: 'Every job of the run on one timeline, with its queue time. Two matrix groups reach far past the rest, and the run ends only when the longest one does.', link: { label: 'Read the portal tour', to: 'portal' } },
  { id: 'failures', label: 'Failures', question: 'Why did it fail, and has it failed before?', text: 'Failed jobs are grouped by cause, with a hint, the log lines that support it and the runs where the same failure appeared.', link: { label: 'Read about diagnosis', to: 'diagnosis' } },
  { id: 'trends', label: 'Trends', question: 'Is CI getting slower or flakier?', text: 'Runs, failure rate, median and 95th percentile duration, queue time and default branch health for the range you pick, with charts under the numbers.', link: { label: 'Read the portal tour', to: 'portal' } },
  { id: 'logs', label: 'Logs', question: 'Where is the line I need?', text: 'Search log lines by text and by repository, workflow, job, step and level. A histogram shows the matches over time with the errors marked, and facets list the most frequent values.', link: { label: 'Read the portal tour', to: 'portal' } },
  { id: 'alerting', label: 'Alerting', question: 'Which rules are watching?', text: 'Twelve rules grouped by duration, sharding, cache, resources and failures, each with its detector code. They live in the configuration file and show here read-only, with a snippet to copy.', link: { label: 'Read the configuration guide', to: 'config' } },
] as const satisfies readonly GalleryStop[];

export const gallery = {
  title: 'See the portal as it runs.',
  lead: 'These are captures of the portal running on demo data. Each screen answers one question you ask when a pipeline is slow, red or expensive.',
  stops,
} as const;
