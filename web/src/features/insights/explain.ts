import { duration, pct, ratio as ratioLabel, usd } from '../../lib/format'
import type { Finding } from '../../model/types'
import { againstUsual, plainTitle } from '../run/insight'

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

const share = (v: number | null): string => (v === null ? '–' : pct(v * 100, 0))

/** A sentence of a detector in the words of the page: a duration instead of raw seconds, one job instead of 1 jobs, no word twice. */
export const readable = (sentence: string): string =>
  sentence
    .replace(/^(\d+)x the same (.+?) step:/, 'The same $2 step $1 times,')
    .replace(/\b(\d+) s\b/g, (_, s: string) => duration(Number(s)))
    .replace(/\b1 (job|step|run|time|test)s\b/g, '1 $1')
    .replace(/^(\w)(\w*) \1\2\b/, (_, first: string, rest: string) => first.toUpperCase() + rest)

/** The title of an insight as a list shows it. */
export const titleOf = ({ occurrence, title }: { occurrence: Finding | null; title: string }): string =>
  readable(occurrence ? plainTitle(occurrence) : title).replace(/ of runner time$/, ' in all')

/** One sentence that says what the detector saw, built only from the finding's own numbers; falls back to its title. */
export const happenedOf = (f: Finding): string => {
  const e = (k: string): number | null => num(f, k)
  switch (f.detector) {
    case 'PAR001': {
      const max = e('max_s')
      const mean = e('mean_s')
      const ratio = e('ratio')
      if (max === null || mean === null) break
      const of = e('jobs') === null ? 'the jobs' : `${e('jobs')} jobs`
      return `The slowest of ${of} in this matrix ran ${seconds(max)} against a mean of ${seconds(mean)}${ratio === null ? '' : `, ${ratioLabel(ratio)} the mean`}.`
    }
    case 'PAR002': {
      const path = e('path_s')
      const wall = e('wall_s')
      const jobs = e('jobs')
      if (wall === null || jobs === null) break
      const sum = path !== null && path <= wall ? `, ${seconds(path)} of work in all` : ''
      return `${jobs} jobs ran one after another up to the end of the ${seconds(wall)} run${sum}. Only these jobs decide when the run ends.`
    }
    case 'PAR004': {
      const step = e('step_s')
      const job = e('job_s')
      if (step === null || job === null) break
      const copies = e('jobs') ?? 1
      return `One step takes ${share(e('share'))} of its job (${seconds(step)} of ${seconds(job)})${copies > 1 ? `, and the same step repeats in ${copies} jobs` : ''}.`
    }
    case 'PAR005': {
      const total = e('total_s')
      const jobs = e('jobs')
      if (total === null || jobs === null) break
      return `The same step ran in ${jobs} jobs: ${seconds(total)} of runner time in all, ${seconds(e('mean_s'))} each.`
    }
    case 'PAR006': {
      const jobs = e('jobs')
      const total = e('total_s')
      const worst = e('worst_s')
      if (jobs === null || total === null || worst === null) break
      return `${jobs} ${jobs === 1 ? 'job' : 'jobs'} waited for a runner: ${seconds(total)} in total, the longest ${seconds(worst)}.`
    }
    case 'QUE001': {
      const jobs = e('jobs')
      const p95 = e('p95_s')
      if (jobs === null || p95 === null) break
      return `${jobs} jobs on one runner label waited for a runner: the p95 wait was ${seconds(p95)}, the median ${seconds(e('p50_s'))}.`
    }
    case 'SET001': {
      const setup = e('setup_s')
      const job = e('job_s')
      if (setup === null || job === null) break
      return `Setup steps took ${seconds(setup)} of a ${seconds(job)} job (${share(e('share'))}).`
    }
    case 'CAC001': {
      const step = e('step_s')
      if (step === null) break
      return `A cache step took up to ${seconds(step)}, ${seconds(e('total_step_s'))} in total across ${e('jobs') ?? 1} ${e('jobs') === 1 ? 'job' : 'jobs'}.`
    }
    case 'RES001': {
      const cpu = e('cpu_avg')
      const cores = e('cores')
      if (cpu === null || cores === null) break
      return `The runner averaged ${pct(cpu, 0)} CPU on ${cores} cores over ${seconds(e('job_s'))}.`
    }
    case 'RES002':
      return e('hot_samples') === null
        ? f.title
        : `CPU stayed saturated for ${e('hot_samples')} runner samples in a row; the busiest 5% of the step ran at ${pct(e('cpu_p95'), 0)}.`
    case 'RES003': {
      const oom = e('oom_kills') ?? 0
      if (oom > 0)
        return `The kernel killed a process for lack of memory ${oom} ${oom === 1 ? 'time' : 'times'} during this step.`
      return e('hot_samples') === null
        ? f.title
        : `Memory stayed above its limit for ${e('hot_samples')} runner samples in a row and peaked at ${pct(e('mem_peak_pct'), 0)}.`
    }
    case 'RES004':
      return e('hot_samples') === null
        ? f.title
        : `The step waited on the disk for ${e('hot_samples')} runner samples in a row; disk wait averaged ${pct(e('iowait_avg'), 0)}.`
    case 'REL003': {
      const run = e('duration_s')
      const limit = e('timeout_s')
      if (run === null || limit === null) break
      return `The job ran ${seconds(run)} against a timeout of ${seconds(limit)}, ${share(run / limit)} of the limit.`
    }
    case 'REG001': {
      const now = e('current_s')
      const usual = e('median_s')
      if (now === null || usual === null) break
      const longer = usual > 0 ? `: ${againstUsual((100 * (now - usual)) / usual)}` : ''
      return `It took ${seconds(now)}, usually ${seconds(usual)}${longer}. Usual is the median of ${e('history_runs') ?? 'the'} earlier runs.`
    }
    case 'CST001': {
      const minutes = e('billed_min')
      if (minutes === null) break
      const cost = e('cost')
      return `The run billed ${minutes} minutes${cost === null ? '' : `, about ${usd(cost)} at list price`}.`
    }
  }
  return f.title
}

const MATTERS: Record<string, string> = {
  PAR001: 'A matrix group ends only when its slowest job ends, so the faster jobs finish early and sit idle.',
  PAR002: 'Making any job off this chain faster leaves the run time unchanged.',
  PAR004: 'A job cannot finish faster than its longest step.',
  PAR005: 'Every extra copy bills runner minutes and delays the jobs that wait on it.',
  PAR006:
    'Time spent waiting for a runner is time no work happens, and it hides how fast the jobs really are.',
  QUE001:
    'A pool that keeps jobs waiting at the p95 is short of runners, so every run on that label ends later than its jobs need.',
  SET001: 'Setup repeats on every run and bills like real work.',
  CAC001: 'A cache that restores slowly can cost more than the work it saves.',
  RES001: 'The job holds cores it does not use, so the runner costs more than the work needs.',
  RES002: 'A saturated CPU is the limit of the step: only more cores or less work per job shorten it.',
  RES003: 'At the memory limit a step slows down or is killed, and the run fails without a result.',
  RES004: 'Time spent waiting on the disk is time the CPU does nothing.',
  REL003: 'A job that reaches its timeout is cancelled, and the run fails with no result.',
  REG001:
    'A slowdown that stays makes every later run slower, and the cause is easiest to find while it is recent.',
  CST001: 'This is where the billed minutes of the run went.',
}

/** The one-line reason the detector's finding is worth fixing. */
export const matterOf = (f: Finding): string =>
  f.detector === 'PAR004' && num(f, 'path_jobs') === 0
    ? 'Every runner minute is billed, also in a job that the run does not wait for.'
    : (MATTERS[f.detector] ?? '')

/** What each occurrence is estimated to cost, with the estimate's own method; null when the detector gives no estimate. */
export const costOf = (f: Finding): { text: string; method: string } | null => {
  const s = f.savings.seconds
  const u = f.savings.usd
  if (!s && !u) return null
  const parts = [
    s ? `${duration(s)} of ${f.detector === 'PAR005' ? 'runner time' : 'time'}` : '',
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
      note: 'Hand each shard the same recorded time, not the same number of files.',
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
    note: 'Move the step to a larger runner, or shard it across jobs.',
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
