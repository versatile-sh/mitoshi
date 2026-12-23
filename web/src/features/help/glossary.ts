export type Term = { term: string; meaning: string }

export const GLOSSARY: Term[] = [
  {
    term: 'Better or worse',
    meaning:
      'A run, job or step compared with its usual time. With too few earlier runs it says unknown.',
  },
  {
    term: 'Billed minutes',
    meaning:
      'Hosted runner minutes at list price, rounded up per job. The cost shown is an estimate, not an invoice.',
  },
  {
    term: 'Dominant step',
    meaning: 'A step that takes over 50% of its job and at least 120 s. Split it or speed it up (PAR004).',
  },
  {
    term: 'Finding',
    meaning:
      'One detector result: a severity (critical, high, medium, low or info), a confidence, the evidence, what it was compared with, an estimated saving and an action. Mitoshi never runs the action.',
  },
  {
    term: 'Flaky',
    meaning:
      'A failure that passed when the same commit was run again (FAIL007). Repeat the test, fix the race, and track a quarantine.',
  },
  {
    term: 'Footprint',
    meaning: 'The CPU, memory, disk and pressure of the runner during a step, from the sampler.',
  },
  {
    term: 'Longest path',
    meaning:
      'The chain of jobs, linked by needs, that decides when the run ends, also called the critical path. Speeding up a job off the path does not shorten the run (PAR002).',
  },
  {
    term: 'Median (p50) and p90',
    meaning:
      'p50 is the duration half of the runs beat. p90 is the one nine in ten beat; it shows the slow tail.',
  },
  {
    term: 'Now versus ideal',
    meaning:
      'Every insight states where the run is now and what it is compared with: the slowest shard against an even split, a step against its usual time, setup against the whole job, CPU against the 90% line.',
  },
  {
    term: 'Only reports other jobs',
    meaning:
      'Said of a job such as All checks or ci-ok, often called a gate: it turns red only because another job failed. Its own log says nothing, so Mitoshi points to the jobs that broke.',
  },
  {
    term: 'Queue time',
    meaning:
      'The wait between a job being queued and a runner starting it. Reported from 60 s per job (PAR006) and as a p95 per runner label (QUE001); over 10 minutes it is a delivery issue (OPS002).',
  },
  {
    term: 'Runner time and wall time',
    meaning:
      'Wall time is the first start to the last end. Runner time adds every job, so it is larger when jobs run in parallel.',
  },
  {
    term: 'Sampler',
    meaning:
      'A step you add to a job. It reads CPU, memory, disk, network and pressure every 2 s and records its own CPU and memory; it exits 0 on its own errors, so it does not fail the job.',
  },
  {
    term: 'Saturation',
    meaning:
      'A runner resource at its limit during a step: CPU at 90% or more for two samples (RES002), memory at 90% or more or an OOM kill (RES003), or I/O wait at 20% or more (RES004). Needs the sampler.',
  },
  {
    term: 'Shard imbalance',
    meaning:
      'A matrix group whose slowest job runs much longer than its siblings: flagged at 1.25 times the group mean and at least 30 s slower (PAR001). Rebalance so siblings finish together.',
  },
  {
    term: 'Usual time',
    meaning:
      'The median time of the same job or step in the last green runs of the same workflow and branch: ten runs, unless you set another number. A job or step is slower than usual when it takes at least 15% and 20 s longer (REG001). With fewer than five earlier runs there is nothing to compare with.',
  },
]
