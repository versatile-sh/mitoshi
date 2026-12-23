/** A word of the pages, explained in plain words; `also` is the name a specialist would look for. */
export type Term = { term: string; also?: string; meaning: string }

export const GLOSSARY: Term[] = [
  {
    term: 'Artifact',
    meaning:
      'A file that a job keeps after it ended, for example a build or a test report. Another job can pick it up, and you can download it. Keep the report of your tests as one, and Mitoshi shows each test.',
  },
  {
    term: 'At its limit',
    also: 'saturation',
    meaning:
      'The machine had no more to give while a step ran: its processor was at least 90% busy (RES002), its memory was at least 90% full (RES003), or the step spent a fifth of its time waiting for the disk (RES004). Take a machine with more of what was missing, or split the step. Only the sampler can see this.',
  },
  {
    term: 'Attempt',
    meaning:
      'One try of a run. A run that somebody starts again keeps its number and its code, and gets attempt 2. When only a later attempt passes, the run counts as flaky.',
  },
  {
    term: 'Billed minutes',
    meaning:
      'Every job rounded up to a full minute, because GitHub counts like that. Three jobs of 1m 10s are 6 billed minutes. On the Cost page a minute on Windows counts twice and one on macOS ten times. The cost is an estimate at list price, not an invoice.',
  },
  {
    term: 'Delivery',
    also: 'DORA metrics',
    meaning:
      'Four figures about how changes reach the people who use them: how often you ship, how long a change takes to get there, how many changes break something, and how long the repair takes.',
  },
  {
    term: 'Destination',
    also: 'sink, the name in the configuration file',
    meaning:
      'A place that takes the messages of Mitoshi: a channel in Slack, Teams or Discord, PagerDuty, or an address of your own. In Alerting, Destinations you connect one and send it a test.',
  },
  {
    term: 'Detector',
    meaning:
      'One of the checks that Mitoshi makes on every run it reads. Each looks for one thing, for example a job that comes close to its time limit, and writes a finding when it sees it. In Settings, Detectors you switch one off or change its numbers.',
  },
  {
    term: 'Duration and machine time',
    also: 'wall time and runner time',
    meaning:
      'Duration is how long you wait for a run. Machine time is what all its machines worked, added up, and that is what a bill counts. Three jobs of 4 minutes, side by side: you wait 4 minutes and use 12 of machine time. More machines make a run shorter; only less work makes it cheaper.',
  },
  {
    term: 'Failure rate',
    meaning:
      'The share of runs that failed or ran into their time limit, among those that passed or failed. Of 39 such runs 26 failed: 66.7%. Cancelled and skipped runs do not count, because nobody learned from them whether the code works.',
  },
  {
    term: 'Finding',
    also: 'insight',
    meaning:
      'Something Mitoshi noticed in a run that costs time or money, or that broke it. It says how bad it is, how sure Mitoshi is, the figures behind it and what to do first. Mitoshi only tells you: it never changes a workflow.',
  },
  {
    term: 'Flaky',
    meaning:
      'Fails, and then passes with the same code (FAIL007). Nothing was repaired, so chance decides: the order of the tests, the clock, the network. Run it again to go on, then find out what it depends on.',
  },
  {
    term: 'Getting ready',
    also: 'setup',
    meaning:
      'The part of a job before its real work: fetching the code, the tools and the packages. Reported when it takes more than a quarter of the job (SET001). Keep the tools in a cache or in a ready-made image.',
  },
  {
    term: 'Longest path',
    also: 'critical path',
    meaning:
      'The jobs that ran one after the other until the run ended. Only they decide when it ends. A build takes 3 minutes, then the tests take 8, and a lint of 2 runs beside them: the run takes 11, and a faster lint changes nothing. Make the longest job of the path faster first (PAR002).',
  },
  {
    term: 'Matrix',
    meaning:
      'One job of a workflow that GitHub starts several times at once, each time with other values: on Linux, on Windows and on macOS, for example. The values stand in brackets behind the name of the job.',
  },
  {
    term: 'One long step',
    also: 'dominant step',
    meaning:
      'A step that takes more than half of its job, and at least 2 minutes (PAR004). The job cannot end before it does. Split it over several machines, or make it faster.',
  },
  {
    term: 'Only reports other jobs',
    also: 'gate',
    meaning:
      'A job, often called All checks or ci-ok, that waits for the others and repeats their result. It is red because one of them is, and its own log says nothing. Open the job that broke: Mitoshi names it.',
  },
  {
    term: 'Quarantine',
    meaning:
      'A flaky test that a person set aside, with a reason and a day on which that ends. It still runs and its failures are shown, but they send no alert and turn no badge red. It buys time to repair the test, nothing more.',
  },
  {
    term: 'Run, job and step',
    meaning:
      'Each time a workflow starts is a run. A run has jobs, each on a machine of its own, and they can work side by side. A job has steps, one after the other.',
  },
  {
    term: 'Runner',
    meaning:
      'The machine that runs one job. GitHub lends you one, or you run your own. The label of a job, for example ubuntu-latest, says which kind it asks for.',
  },
  {
    term: 'Sampler',
    meaning:
      'A small program that you add to a job. Every 2 seconds it notes how busy the processor, the memory, the disk and the network of the machine are. Without it Mitoshi knows how long a step took; with it, also why.',
  },
  {
    term: 'Shard',
    meaning:
      'One part of a piece of work that was split over several machines, most often the tests. Shard 2 of 4 runs the second quarter of them. All parts run at the same time, so the run waits for the slowest one.',
  },
  {
    term: 'Slower than usual',
    also: 'regression',
    meaning:
      'A job or step that took at least 15% and 20 seconds longer than its usual time (REG001). From 2 minutes lost it is medium, from 5 minutes high. Look at what changed since the last run of usual length.',
  },
  {
    term: 'Slowest 5%',
    also: 'p95 or 95th percentile',
    meaning:
      'The time that 95 of 100 runs or jobs stayed within; the other 5 took longer. When it says 14 minutes and the usual time is 5, most people wait about 5 minutes and one in twenty waits 14 or more. Look at what those few have in common.',
  },
  {
    term: 'Time to green',
    meaning:
      'How long the default branch stays red: from the run that failed to the next one that passed. Red at 10:00 and green at 10:40 is 40 minutes. While it is red, nobody can tell whether a new change works.',
  },
  {
    term: 'Uneven split',
    also: 'shard imbalance',
    meaning:
      'Several machines share one piece of work, and one of them gets much more of it. Three machines take 2, 2 and 6 minutes: the run waits for the 6, although an even split would end after 3m 20s. Split by how long the work takes, not by the number of files (PAR001).',
  },
  {
    term: 'Usual time',
    also: 'median',
    meaning:
      'The middle one of the last 10 good runs of the same workflow and branch. Of 4, 5, 5, 6 and 20 minutes it is 5: one very slow run does not move it. With fewer than 5 earlier runs there is nothing to compare with. On a page with a time range it is the middle one of the runs in that range.',
  },
  {
    term: 'Waiting time',
    also: 'queue time',
    meaning:
      'How long a job waited for a free machine before it started. Ten jobs and four machines: six of them wait. Reported when a job waits a minute (PAR006), or when one in twenty jobs waits 2 minutes or more for the same kind of machine (QUE001). Add machines, or start fewer jobs at once.',
  },
  {
    term: 'Webhook',
    meaning:
      'An address that takes a message the moment something happens. GitHub sends one to Mitoshi when a run ends, and Mitoshi sends one to the address you made in Slack.',
  },
]
