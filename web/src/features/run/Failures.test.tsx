import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { JobView, RunView } from '../../model/types'
import type { Diagnosis, Failure } from '../diagnosis/types'
import { jobLogApi } from '../joblog/api'
import diagnosis from '../diagnosis/diagnosis.css?raw'
import { Failures } from './Failures'
import findings from './findings.css?raw'
import type { RunRoute } from './tabs'
import { job, view } from './testViews'

const small = vi.hoisted(() => ({ on: false }))

vi.mock('../../lib/media', () => ({ useMedia: () => small.on }))
vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))
vi.stubGlobal('location', { pathname: '/', search: '', origin: '' })

afterEach(() => {
  small.on = false
})

const route = (over: Partial<RunRoute> = {}): RunRoute => ({
  name: 'run',
  repo: 'o/r',
  id: 1,
  attempt: 1,
  tab: 'failures',
  ...over,
})

const fail = (id: string, over: Partial<Failure> = {}): Failure => ({
  id,
  job_id: 1,
  kind: 'test',
  title: `${id} failed`,
  message: '',
  excerpt: null,
  hint: '',
  ...over,
})

const started_at = '2026-12-18T10:00:00Z'

const jobs: JobView[] = [
  job({ id: 1, name: 'unit', conclusion: 'failure', started_at }),
  job({ id: 2, name: 'lint', conclusion: 'failure', started_at }),
  job({ id: 3, name: 'ci-ok', conclusion: 'failure', started_at }),
  job({ id: 4, name: 'docs', conclusion: 'success', started_at }),
]

const test = fail('TestSum', {
  message: 'got 3, want 2',
  hint: 'Run `go test ./sum` alone.',
  log_line: 2,
  excerpt: ['=== RUN TestSum', '--- FAIL: TestSum'],
})
const lint = fail('unused', { job_id: 2, kind: 'lint', tool: 'golangci-lint', log_line: 1 })
const gate = fail('Gate', {
  job_id: 3,
  kind: 'gate',
  upstream: ['TestSum', 'unused'],
  message: 'its own log holds no cause',
})

const read = (failures: Failure[], over: Partial<Diagnosis> = {}): Diagnosis => ({
  failures,
  annotations: null,
  delivery: null,
  ...over,
})

type Given = {
  data?: Diagnosis
  error?: unknown
  at?: Partial<RunRoute>
  of?: RunView
  log?: string
}

const render = ({
  data,
  error,
  at = {},
  of = view(jobs, 'completed'),
  log = 'one\ntwo\n',
}: Given): string => {
  const store = createStore()
  for (const j of of.jobs ?? [])
    store.dispatch(
      jobLogApi.util.upsertQueryEntries([
        {
          endpointName: 'jobLog',
          arg: { repo: 'o/r', id: 1, attempt: 1, job: j.id, done: j.status === 'completed' },
          value: { text: log, skipped: 0 },
        },
      ]),
    )
  return renderToStaticMarkup(
    <Provider store={store}>
      <Failures view={of} route={route(at)} diagnosis={{ currentData: data, error, refetch: () => null }} />
    </Provider>,
  )
}

const panel = (html: string, id: string): string => {
  const at = html.indexOf(`<section id="${id}"`)
  return at < 0 ? '' : html.slice(at)
}

const listOf = (html: string): string => {
  const own = panel(html, 'failures')
  const next = own.indexOf('<section id="failure"')
  return next < 0 ? own : own.slice(0, next)
}

const picked = (html: string): string =>
  /aria-current="true"[^>]*>.*?finding-title">(.*?)<\/span>/.exec(html)?.[1] ?? ''

describe('Failures', () => {
  it('starts with the first failure open and marked, and its own log beside the list', () => {
    const html = render({ data: read([test, lint, gate]) })
    expect(picked(html)).toBe('TestSum failed')
    const open = panel(html, 'failure')
    expect(open).toContain('got 3, want 2')
    expect(open).toMatch(/What to do:<\/b> Run <code class="mono">go test \.\/sum<\/code> alone\./)
    expect(open).toContain('class="logs"')
    expect(html).toContain('3 of 4 jobs')
  })

  it('leaves the message to the log when the marked line holds it, but not to the log of another job', () => {
    const said = fail('Race', {
      message: 'race detected',
      log_line: 2,
      job_ids: [1, 2],
      excerpt: ['go test', 'WARNING: race detected'],
    })
    expect(panel(render({ data: read([said]) }), 'failure')).not.toContain('race detected')
    const other = render({ data: read([said]), at: { open: ['Race'], job: 2 } })
    expect(panel(other, 'failure')).toContain('<p>race detected</p>')
  })

  it('opens the failure the address names, or the one at a place in a log', () => {
    expect(picked(render({ data: read([test, lint]), at: { open: ['unused'] } }))).toBe('unused failed')
    expect(picked(render({ data: read([test, lint]), at: { job: 2, line: 1 } }))).toBe('unused failed')
    expect(picked(render({ data: read([test, lint]), at: { job: 4 } }))).toBe('TestSum failed')
  })

  it('has no link in the list: each answer opens beside it, and the control that leaves says where to', () => {
    const html = render({ data: read([test, lint, gate]) })
    expect(listOf(html)).not.toContain('<a ')
    expect(panel(html, 'failure')).toMatch(/<a [^>]*tab=jobs[^>]*class="route-link goes"[^>]*>Open in Jobs</)
  })

  it('sets jobs that only report others apart, and one shows the failures behind it instead of its log', () => {
    const html = render({ data: read([test, lint, gate]), at: { open: ['Gate'] } })
    expect(listOf(html)).toMatch(/finding-group">Only report other jobs .*?Gate failed/)
    const open = panel(html, 'failure')
    expect(open).toContain('these failures are fixed')
    expect(open.match(/class="finding-row has-mark"/g)).toHaveLength(2)
    expect(open).not.toContain('holds no cause')
    expect(open).not.toContain('class="logs"')
  })

  it('sets what came after another failure apart, and leads from it to the first one', () => {
    const later = fail('Command', { job_id: 2, kind: 'dependency', upstream: ['TestSum'] })
    const html = render({ data: read([test, later, gate]), at: { open: ['Command'] } })
    expect(picked(html)).toBe('Command failed')
    expect(listOf(html)).toMatch(
      /TestSum failed.*Later failures .*Command failed.*Only report other jobs .*Gate failed/,
    )
    const open = panel(html, 'failure')
    expect(open).toMatch(/Start with<\/b> <a [^>]*job=1[^>]*open=TestSum[^>]*>TestSum failed<\/a>/)
    expect(open).toContain('unit had failed before this job ran, and this job needs it.')
    expect(open).toContain('class="logs')
  })

  it('says of a later step that an earlier one of its job had failed', () => {
    const later = fail('Upload', { upstream: ['TestSum'] })
    const html = render({ data: read([test, later]), at: { open: ['Upload'] } })
    expect(panel(html, 'failure')).toContain('that step had failed before this one ran.')
  })

  it('lists a failed job that has no diagnosis, so that the list is never empty beside a log', () => {
    const html = render({ data: read([]) })
    expect(listOf(html).match(/class="finding-row/g)).toHaveLength(3)
    expect(panel(html, 'failure')).toContain('No cause was read from its log.')
  })

  it('still lists the failed jobs when the diagnosis cannot be read', () => {
    const html = render({ error: { status: 500, data: { title: 'Broken' } } })
    expect(html).toContain('Try again')
    expect(listOf(html).match(/class="finding-row/g)).toHaveLength(3)
  })

  it('says how many jobs ended how when none failed', () => {
    const passed = [job({ id: 1, conclusion: 'success' }), job({ id: 2, conclusion: 'skipped' })]
    expect(render({ data: read([]), of: view(passed, 'completed') })).toContain(
      '2 jobs: 1 passed, 1 skipped.',
    )
    expect(render({ data: read([]), of: view(passed.slice(0, 1), 'completed') })).toContain(
      'The only job passed.',
    )
    const live = [
      job({ id: 1, conclusion: 'success' }),
      job({ id: 2, status: 'in_progress', conclusion: '' }),
    ]
    expect(render({ data: read([]), of: view(live) })).toContain('1 of 2 jobs done.')
  })

  it('says that a run did not start instead of calling it clean', () => {
    const v = view([], 'completed')
    const html = render({ data: read([]), of: { ...v, run: { ...v.run, conclusion: 'startup_failure' } } })
    expect(html).toContain('This run did not start')
    expect(html).not.toContain('No job failed')
  })

  it('keeps what the server noticed under the failures, as facts and not as cards', () => {
    const html = render({
      data: read([test], {
        delivery: [{ kind: 'queued_too_long', detail: 'Job unit waited 14 min', at: '2026-12-18T00:00:00Z' }],
      }),
    })
    expect(listOf(html)).toMatch(
      /TestSum failed.*Also noticed.*A job waited too long.*Job unit waited 14 min/,
    )
  })
})

describe('Failures on a small screen', () => {
  it('lists the failures alone until one is picked', () => {
    small.on = true
    const html = render({ data: read([test, lint]) })
    expect(html).not.toContain('aria-current')
    expect(html).not.toContain('class="excerpt')
    expect(html).not.toContain('class="logs"')
  })
})

describe('the facts of a failure', () => {
  it('give the picker of the job a line as tall as it is, so that it never lies on the next one', () => {
    expect(findings).toMatch(/\.failure > \.finding-facts \{\s*min-block-size: var\(--control-height\);/)
    expect(findings).not.toMatch(/popover-trigger[^}]*margin/)
  })
})

describe('log lines at a failure', () => {
  it('wrap and never scroll by themselves', () => {
    expect(diagnosis).toMatch(/\.excerpt\.is-whole \{\s*max-block-size: none;\s*overflow: visible;/)
    expect(diagnosis).toMatch(/\.excerpt\.is-whole > \.ex-line \{[^}]*white-space: pre-wrap;/)
  })
  it('leave the log under a long cause at least 14 rem', () => {
    expect(findings).toMatch(/\.failure \+ \.logs \{\s*flex: 1 0 14rem;/)
  })
})
