import { duration, usd } from '../../lib/format'
import type { Finding } from '../../model/types'
import { plainTitle } from '../run/insight'

export type Fix = { lang: 'yaml' | 'bash'; code: string; note: string }

export type Where = { repo?: string | undefined; workflow?: string | undefined }

const num = (f: Finding, key: string): number | null => {
  const v = f.evidence?.[key]?.v
  return typeof v === 'number' && Number.isFinite(v) ? v : null
}

const text = (f: Finding, key: string): string => f.untrusted?.[key] ?? ''

const quote = (s: string): string => JSON.stringify(s)

const shell = (s: string): string => `'${s.replaceAll("'", `'\\''`)}'`

const expr = (inner: string): string => `\${{ ${inner} }}`

const clamp = (v: number, lo: number, hi: number): number => Math.min(hi, Math.max(lo, v))

const seconds = (v: number | null): string => (v === null ? '–' : duration(v))

/** The title of an insight as a list shows it. */
export const titleOf = ({ occurrence, title }: { occurrence: Finding | null; title: string }): string =>
  occurrence ? plainTitle(occurrence) : title

/** What each occurrence is estimated to cost, with the estimate's own method; null when the detector gives no estimate. */
export const costOf = (f: Finding): { text: string; method: string } | null => {
  const s = f.savings.seconds
  const u = f.savings.usd
  if (!s && !u) return null
  const parts = [
    s ? `${duration(s)} of ${f.detector === 'PAR005' ? 'machine time' : 'time'}` : '',
    u ? usd(u) : '',
  ]
  return { text: parts.filter(Boolean).join(' and '), method: f.savings.method ?? '' }
}

const range = (n: number): string => Array.from({ length: n }, (_, i) => i + 1).join(', ')

const fixes: Record<string, (f: Finding, where: Where) => Fix | null> = {
  rebalance_shards: (f) => {
    const n = clamp(Math.round(num(f, 'jobs') ?? 4), 2, 32)
    return {
      lang: 'yaml',
      note: 'Give each part the same amount of time, as it was recorded, not the same number of files.',
      code: [
        'strategy:',
        '  fail-fast: false',
        '  matrix:',
        `    shard: [${range(n)}]`,
        'steps:',
        `  - run: npx jest --shard=${expr('matrix.shard')}/${n}`,
        `  - run: pytest --splits ${n} --group ${expr('matrix.shard')} --durations-path .test_durations`,
      ].join('\n'),
    }
  },
  split_step: (f) => {
    const step = text(f, 'step')
    return {
      lang: 'yaml',
      note: 'Run the long step as parallel parts, each with its own slice of the work.',
      code: [
        'strategy:',
        '  fail-fast: false',
        '  matrix:',
        '    part: [1, 2, 3]',
        'steps:',
        `  - name: ${quote(`${step || 'Long step'} (part ${expr('matrix.part')} of 3)`)}`,
        `    run: ./run-part.sh ${expr('matrix.part')} 3`,
      ].join('\n'),
    }
  },
  speed_up_step: (f) => {
    const step = text(f, 'step')
    return {
      lang: 'yaml',
      note: 'Keep what the step makes for the next run. More machines would shorten this job, not the run.',
      code: [
        'steps:',
        '  - uses: actions/cache@v4',
        '    with:',
        '      path: <the folder the step fills>',
        `      key: ${expr('runner.os')}-step-${expr("hashFiles('<the files the step reads>')")}`,
        `  - name: ${quote(step || 'Long step')}`,
        '    run: ./run-step.sh',
      ].join('\n'),
    }
  },
  share_step_result: (f) => {
    const step = text(f, 'step')
    return {
      lang: 'yaml',
      note: 'Build once, then hand the output to the other jobs.',
      code: [
        'jobs:',
        '  build:',
        '    runs-on: ubuntu-latest',
        '    steps:',
        '      - uses: actions/checkout@v4',
        `      - name: ${quote(step || 'Build')}`,
        '        run: ./build.sh',
        '      - uses: actions/upload-artifact@v4',
        '        with:',
        '          name: build',
        '          path: dist/',
        '  test:',
        '    needs: build',
        '    runs-on: ubuntu-latest',
        '    steps:',
        '      - uses: actions/download-artifact@v4',
        '        with:',
        '          name: build',
      ].join('\n'),
    }
  },
  reduce_setup: () => ({
    lang: 'yaml',
    note: 'Restore the toolchain and dependencies from a cache keyed on the lock file.',
    code: [
      '- uses: actions/cache@v4',
      '  with:',
      '    path: |',
      '      ~/.cache',
      '      ~/.npm',
      `    key: ${expr('runner.os')}-tools-${expr("hashFiles('**/package-lock.json', '**/go.sum', '**/requirements.txt')")}`,
      '    restore-keys: |',
      `      ${expr('runner.os')}-tools-`,
    ].join('\n'),
  }),
  review_cache: () => ({
    lang: 'yaml',
    note: 'Key the cache on the lock file, keep it small, and let an older cache seed a miss.',
    code: [
      '- uses: actions/cache@v4',
      '  with:',
      '    path: <the folder to cache>',
      `    key: ${expr('runner.os')}-deps-${expr("hashFiles('**/lockfile')")}`,
      '    restore-keys: |',
      `      ${expr('runner.os')}-deps-`,
      '- run: du -sh <the folder to cache>',
    ].join('\n'),
  }),
  raise_or_cut_timeout: (f) => {
    const run = num(f, 'duration_s')
    const minutes = run === null ? 30 : Math.max(5, Math.ceil((run * 1.25) / 60 / 5) * 5)
    return {
      lang: 'yaml',
      note: `Cut the job first. If the work really takes this long, leave about 25% above the ${seconds(run)} seen here.`,
      code: ['jobs:', '  <job>:', `    timeout-minutes: ${minutes}`].join('\n'),
    }
  },
  add_runner_capacity: () => ({
    lang: 'yaml',
    note: 'Cancel runs that a newer push replaced, so they stop queuing behind each other.',
    code: [
      'concurrency:',
      `  group: ${expr('github.workflow')}-${expr('github.ref')}`,
      '  cancel-in-progress: true',
    ].join('\n'),
  }),
  shorten_critical_path: (f) => {
    const path = text(f, 'path')
    return {
      lang: 'yaml',
      note: path
        ? `These jobs run in sequence: ${path}. Drop any needs: link that is not a real dependency.`
        : 'Drop any needs: link that is not a real dependency.',
      code: ['jobs:', '  test:', '    needs: [build]', '  lint:', '    runs-on: ubuntu-latest'].join('\n'),
    }
  },
  use_smaller_runner_or_parallelize: () => ({
    lang: 'yaml',
    note: 'Use every core the job already holds.',
    code: ['steps:', '  - run: make -j"$(nproc)"', '  - run: go test -p "$(nproc)" ./...'].join('\n'),
  }),
  add_cpu_or_shard: () => ({
    lang: 'yaml',
    note: 'Take a machine with more cores, or split the step over several jobs.',
    code: ['jobs:', '  <job>:', '    runs-on: <a larger runner label of your organization>'].join('\n'),
  }),
  reduce_memory: () => ({
    lang: 'yaml',
    note: 'Print what holds the memory before changing anything.',
    code: ['- run: |', '    free -m', '    ps aux --sort=-%mem | head -5'].join('\n'),
  }),
  reduce_disk_io: () => ({
    lang: 'yaml',
    note: 'Keep scratch files in memory instead of on disk.',
    code: [
      '- run: |',
      '    sudo mkdir -p /mnt/ram',
      '    sudo mount -t tmpfs -o size=4g tmpfs /mnt/ram',
      '    echo "TMPDIR=/mnt/ram" >> "$GITHUB_ENV"',
    ].join('\n'),
  }),
  investigate_regression: (_, where) => {
    const repo = where.repo ?? '<owner>/<repo>'
    const flow = where.workflow ? ` --workflow ${shell(where.workflow)}` : ''
    return {
      lang: 'bash',
      note: 'List recent runs, then compare the commit of a fast one with the commit of the slow one.',
      code: [
        `gh run list --repo ${repo}${flow} --limit 20 --json databaseId,headSha,conclusion,createdAt`,
        'git log --oneline <fast-sha>..<slow-sha>',
      ].join('\n'),
    }
  },
  review_cost: (f) => {
    const mac = num(f, 'billed_min_macos')
    const win = num(f, 'billed_min_windows')
    const which = mac ? 'macOS' : win ? 'Windows' : ''
    return {
      lang: 'yaml',
      note: which
        ? `${which} minutes bill at a higher rate than Linux. Keep them for what only ${which} can prove.`
        : 'Run each job on the cheapest operating system that still proves the change.',
      code: ['jobs:', '  <job>:', '    runs-on: ubuntu-latest'].join('\n'),
    }
  },
}

/** A starting-point snippet for the action a finding suggests, filled from its evidence; null when no safe generic fix exists. */
export const fixOf = (f: Finding, where: Where = {}): Fix | null =>
  fixes[f.action?.kind ?? '']?.(f, where) ?? null

export const CONFIDENCE_MEANING =
  'High means the rule is exact on final data. Medium means a heuristic, or a run that is still going. Low is a hint only.'
