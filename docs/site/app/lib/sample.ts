export type CheckState = 'passed' | 'running' | 'failed';

export type Check = { id: string; name: string; state: CheckState; seconds: number };

export const pullRequest = {
  number: 42,
  title: 'Reduce retries in checkout',
  head: 'fix/checkout-retries',
  base: 'main',
  author: 'maya',
  run: 184,
  workflow: 'ci.yml',
} as const;

export const checks: Check[] = [
  { id: 'lint', name: 'Lint', state: 'passed', seconds: 74 },
  { id: 'build', name: 'Build', state: 'passed', seconds: 131 },
  { id: 'types', name: 'Typecheck', state: 'passed', seconds: 58 },
  { id: 'tests', name: 'Tests', state: 'running', seconds: 312 },
];

export type Shard = { id: number; minutes: number; state: 'passed' | 'failed' };

export const shards: Shard[] = [
  { id: 1, minutes: 4, state: 'passed' },
  { id: 2, minutes: 4, state: 'passed' },
  { id: 3, minutes: 8, state: 'failed' },
  { id: 4, minutes: 4, state: 'passed' },
];

export const jobMinutes = 8;
export const idealMinutes = 5;
export const divisibleMinutes = shards.reduce((sum, s) => sum + s.minutes, 0);

export type Step = { name: string; seconds: number; state: 'done' | 'running' | 'queued' };

export const stepsOfShard3: Step[] = [
  { name: 'Set up job', seconds: 6, state: 'done' },
  { name: 'Checkout', seconds: 9, state: 'done' },
  { name: 'Restore cache', seconds: 14, state: 'done' },
  { name: 'Install dependencies', seconds: 41, state: 'done' },
  { name: 'Run tests', seconds: 410, state: 'running' },
];

export const jobSeconds = stepsOfShard3.reduce((sum, s) => sum + s.seconds, 0);
export const elapsedNow = 312;
export const runTestsProgress = 59;

export function clock(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = Math.round(seconds % 60);
  return `${m}:${String(s).padStart(2, '0')}`;
}

export const share = (seconds: number): number => Math.round((seconds / jobSeconds) * 100);

function seeded(seed: number): () => number {
  let a = seed;
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

export const sampleCount = 48;

function series(seed: number, shape: (i: number, noise: number) => number): number[] {
  const noise = seeded(seed);
  return Array.from({ length: sampleCount }, (_, i) => shape(i, noise()));
}

export const resources = {
  cpu: series(7, (i, n) => Math.round(Math.min(98, Math.max(6, (i < 6 ? 30 + i * 9 : i > 40 ? 52 - (i - 40) * 3 : 82) + (n - 0.5) * 22)))),
  memory: series(11, (i, n) => Math.round((1.1 + (i / sampleCount) * 2.4 + (n - 0.5) * 0.18) * 100) / 100),
  disk: series(23, (i, n) => Math.round(Math.max(0, (i % 11 === 3 ? 96 : 14) + (n - 0.5) * 18))),
};

export const resourceUnits = { cpu: '%', memory: ' GB', disk: ' MB/s' } as const;

export type Proc = { id: number; name: string; cpu: number; memory: number; test?: boolean };

export const processes: Proc[] = [
  { id: 2318, name: 'checkout.test', cpu: 78, memory: 1.9, test: true },
  { id: 2290, name: 'postgres', cpu: 11, memory: 0.8 },
  { id: 2204, name: 'go', cpu: 4, memory: 0.4 },
  { id: 1987, name: 'dockerd', cpu: 2, memory: 0.3 },
];

export const failingTest = {
  name: 'TestCheckoutTotals',
  file: 'totals_test.go',
  line: 57,
  message: 'Total() = 4300, want 4200',
  seconds: 0.41,
} as const;

export type LogLine = { n: number; text: string; mark?: boolean };

export type Diagnosis = {
  id: string;
  label: string;
  kind: string;
  title: string;
  hint: string;
  lines: LogLine[];
  earlier: string[];
  verdict: string;
};

export const diagnoses: Diagnosis[] = [
  {
    id: 'test',
    label: 'Failing test',
    kind: 'test',
    title: `${failingTest.name} fails`,
    hint: 'go test ./checkout -run TestCheckoutTotals -count=1',
    lines: [
      { n: 1411, text: '=== RUN   TestCheckoutTotals' },
      { n: 1412, text: `    ${failingTest.file}:${failingTest.line}: ${failingTest.message}`, mark: true },
      { n: 1413, text: `--- FAIL: ${failingTest.name} (${failingTest.seconds}s)` },
      { n: 1414, text: 'FAIL	example.test/checkout	8.214s' },
      { n: 1415, text: '##[error]Process completed with exit code 1.' },
    ],
    earlier: ['Run #171 · failed · same message', 'Run #171 · attempt 2 · passed', 'Run #158 · failed · same message'],
    verdict: 'Seen in 2 earlier runs, once passing on a re-run. Treat it as a possible flaky test and check the order of the sub-tests.',
  },
  {
    id: 'command',
    label: 'Command not found',
    kind: 'dependency',
    title: 'Command not found: golangci-lint',
    hint: 'command -v golangci-lint',
    lines: [
      { n: 212, text: '+ golangci-lint run ./...' },
      { n: 213, text: '/home/runner/work/_temp/run.sh: line 1: golangci-lint: command not found', mark: true },
      { n: 214, text: '##[error]Process completed with exit code 127.' },
    ],
    earlier: ['No earlier run failed with this message'],
    verdict: 'Exit code 127 means the shell could not find the command. Install it in an earlier step or use a runner image that has it.',
  },
];

export const identities = [
  { id: 'maya', name: 'Maya', note: 'Linked to a GitHub login with read access to acme/checkout', allowed: true },
  { id: 'sam', name: 'Sam', note: 'Linked to a GitHub login with no access to acme/checkout', allowed: false },
] as const;

export const sampleTagText = 'Sample data';
