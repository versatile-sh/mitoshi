import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vite-plus/test'
import {
  canonicalPlace,
  e2eTabs,
  href,
  isPage,
  parseRoute,
  repoOf,
  pickTabs,
  repoTabs,
  scopeRepoOf,
  settingsTabs,
  type ResultFilter,
  type Route,
  type TestsFocus,
} from './route'

describe('the queue route', () => {
  it('opens the fleet with every repository, and keeps a chosen filter in the address', () => {
    expect(parseRoute('/queue')).toEqual({ name: 'queue' })
    expect(href({ name: 'queue' })).toBe('/queue')
    expect(href({ name: 'queue', only: 'o/r' })).toBe('/queue?var-repo=o/r')
    expect(parseRoute(href({ name: 'queue', only: 'o/r' }))).toEqual({ name: 'queue', only: 'o/r' })
  })
  it('never counts as a repository scope', () => {
    expect(repoOf({ name: 'queue', only: 'o/r' })).toBeNull()
  })
})

describe('parseRoute', () => {
  it('reads a run route', () => {
    expect(parseRoute('/run/versatile-sh/vtc/123/2')).toEqual({
      name: 'run',
      repo: 'versatile-sh/vtc',
      id: 123,
      attempt: 2,
    })
  })
  it('defaults the attempt to the latest', () => {
    expect(parseRoute('/run/o/r/9')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 0 })
  })
  it('reads the job of a run route from the address', () => {
    expect(parseRoute('/run/o/r/9/1?job=44')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      job: 44,
    })
    expect(parseRoute('/run/o/r/9?job=44')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 0,
      job: 44,
    })
  })
  it('drops a job that is not a positive number', () => {
    expect(parseRoute('/run/o/r/9/1?job=x')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 1 })
    expect(parseRoute('/run/o/r/9/1?job=0')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 1 })
  })
  it('opens the fleet overview by default', () => {
    expect(parseRoute('')).toEqual({ name: 'overview' })
    expect(parseRoute('/')).toEqual({ name: 'overview' })
  })
  it('says not found for an address that names no page, and keeps what was asked for', () => {
    expect(parseRoute('/nowhere')).toEqual({ name: 'notfound', path: '/nowhere' })
    expect(parseRoute('/run/o/r/x')).toEqual({ name: 'notfound', path: '/run/o/r/x' })
    expect(parseRoute('/r/o/r/nowhere')).toEqual({ name: 'notfound', path: '/r/o/r/nowhere' })
  })
  it('reads the old names of pages as aliases', () => {
    expect(parseRoute('/pulls')).toEqual({ name: 'prs' })
    expect(parseRoute('/pulls/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'prs' })
    expect(parseRoute('/audit')).toEqual({ name: 'settings', tab: 'audit' })
    expect(canonicalPlace('/pulls')).toBe('/prs')
    expect(canonicalPlace('/audit')).toBe('/settings/audit')
  })
  it('reads pull request routes', () => {
    expect(parseRoute('/pr/o/r/12')).toEqual({ name: 'pr', repo: 'o/r', number: 12 })
    expect(parseRoute('/pr/o/r/x')).toEqual({ name: 'notfound', path: '/pr/o/r/x' })
  })
  it('round-trips the files tab of a pull request and ignores an unknown one', () => {
    const files: Route = { name: 'pr', repo: 'o/r', number: 12, tab: 'files' }
    expect(href(files)).toBe('/pr/o/r/12?tab=files')
    expect(parseRoute(href(files))).toEqual(files)
    expect(parseRoute('/pr/o/r/12?tab=nope')).toEqual({ name: 'pr', repo: 'o/r', number: 12 })
  })
  it('round-trips a file of a pull request, which only the files tab has', () => {
    const file: Route = { name: 'pr', repo: 'o/r', number: 12, tab: 'files', file: 'web/src/a b.ts' }
    expect(href(file)).toBe('/pr/o/r/12?tab=files&file=web%2Fsrc%2Fa+b.ts')
    expect(parseRoute(href(file))).toEqual(file)
    expect(parseRoute('/pr/o/r/12?tab=tests&file=a.ts')).toEqual({
      name: 'pr',
      repo: 'o/r',
      number: 12,
      tab: 'tests',
    })
  })
  it('round-trips the pipeline tab of a pull request with the run it shows', () => {
    const pipeline: Route = { name: 'pr', repo: 'o/r', number: 12, tab: 'pipeline', run: 501 }
    expect(href(pipeline)).toBe('/pr/o/r/12?tab=pipeline&run=501')
    expect(parseRoute(href(pipeline))).toEqual(pipeline)
    expect(parseRoute('/pr/o/r/12?tab=pipeline&run=x')).toEqual({
      name: 'pr',
      repo: 'o/r',
      number: 12,
      tab: 'pipeline',
    })
    expect(parseRoute('/pr/o/r/12?run=501')).toEqual({ name: 'pr', repo: 'o/r', number: 12 })
  })
  it('keeps the open job of the pipeline of a pull request, on either of its views', () => {
    const at = {
      name: 'pr',
      repo: 'o/r',
      number: 12,
      run: 501,
      job: 7,
      step: 3,
      line: 40,
      pane: 'logs',
    } as const
    for (const tab of ['pipeline', 'timeline'] as const) {
      const open: Route = { ...at, tab }
      expect(href(open)).toBe(`/pr/o/r/12?tab=${tab}&run=501&job=7&step=3&line=40&pane=logs`)
      expect(parseRoute(href(open))).toEqual(open)
    }
  })
  it('drops a job that no run of the pull request holds', () => {
    expect(parseRoute('/pr/o/r/12?tab=pipeline&job=7')).toEqual({
      name: 'pr',
      repo: 'o/r',
      number: 12,
      tab: 'pipeline',
    })
    expect(parseRoute('/pr/o/r/12?tab=tests&run=501&job=7')).toEqual({
      name: 'pr',
      repo: 'o/r',
      number: 12,
      tab: 'tests',
    })
  })
  it('round-trips the workflow file tab of a run', () => {
    const wf: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 1, tab: 'workflow' }
    expect(parseRoute(href(wf))).toEqual(wf)
  })
  it('round-trips the artifacts tab of a run', () => {
    const a: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 1, tab: 'artifacts' }
    expect(parseRoute(href(a))).toEqual(a)
  })
  it('reads the portal pages', () => {
    expect(parseRoute('/repos')).toEqual({ name: 'repos' })
    expect(parseRoute('/local')).toEqual({ name: 'local' })
    expect(parseRoute('/settings')).toEqual({ name: 'settings' })
    expect(parseRoute('/settings/integrations')).toEqual({ name: 'settings', tab: 'integrations' })
    expect(parseRoute('/settings/audit')).toEqual({ name: 'settings', tab: 'audit' })
    expect(parseRoute('/settings/access')).toEqual({ name: 'settings', tab: 'access' })
    expect(parseRoute('/settings/policy')).toEqual({ name: 'settings', tab: 'policy' })
    expect(parseRoute('/settings/compliance')).toEqual({ name: 'settings', tab: 'compliance' })
    expect(parseRoute('/admin')).toEqual({ name: 'overview' })
  })
  it('sends the old integrations and administration routes to Settings and keeps the query', () => {
    expect(parseRoute('/integrations')).toEqual({ name: 'settings', tab: 'integrations' })
    expect(parseRoute('/integrations?open=github')).toEqual({
      name: 'settings',
      tab: 'integrations',
      query: 'open=github',
    })
    expect(parseRoute('/admin/audit?actor=ana&decision=deny')).toEqual({
      name: 'settings',
      tab: 'audit',
      query: 'actor=ana&decision=deny',
    })
    expect(parseRoute('/admin/access')).toEqual({ name: 'settings', tab: 'access' })
    expect(parseRoute('/admin/policy')).toEqual({ name: 'settings', tab: 'policy' })
    expect(parseRoute('/admin/compliance')).toEqual({ name: 'settings', tab: 'compliance' })
    expect(parseRoute('/admin/nowhere')).toEqual({ name: 'overview' })
    expect(href(parseRoute('/integrations?open=github'))).toBe('/settings/integrations?open=github')
  })
})

describe('the setup route', () => {
  it('reads the token and the error code of the address', () => {
    expect(parseRoute('/setup?token=abc&error=exchange_failed')).toEqual({
      name: 'setup',
      token: 'abc',
      error: 'exchange_failed',
    })
  })

  it('is the route without a token for a link that has none', () => {
    expect(parseRoute('/setup')).toEqual({ name: 'setup' })
    expect(parseRoute('/setup?token=')).toEqual({ name: 'setup' })
  })

  it('writes a token that needs escaping in a form it reads back whole', () => {
    const route = { name: 'setup', token: 'a+b/c=d&e' } as const
    expect(parseRoute(href(route))).toEqual(route)
  })

  it('does not throw on a hostile setup address', () => {
    for (const at of ['/setup?token=%', '/setup/%E0%A4%A?token=x', '/setup?token=%00']) {
      expect(() => parseRoute(at)).not.toThrow()
    }
  })
})

describe('repository scope', () => {
  it('opens the overview tab of a repository by default', () => {
    expect(parseRoute('/r/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'overview' })
  })
  it.each(repoTabs)('reads the %s tab', (tab) => {
    expect(parseRoute(`/r/o/r/${tab}`)).toEqual({ name: 'repo', repo: 'o/r', tab })
  })
  it('falls back to the repository list without a full repository name', () => {
    expect(parseRoute('/r')).toEqual({ name: 'repos' })
    expect(parseRoute('/r/o')).toEqual({ name: 'repos' })
  })
  it('redirects the old repository pages to their tab', () => {
    expect(parseRoute('/runs/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'runs' })
    expect(parseRoute('/pipelines/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'runs' })
    expect(parseRoute('/prs/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'prs' })
    expect(parseRoute('/insights/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'insights' })
  })
  it('opens the pull requests of every repository for /prs with no repository', () => {
    expect(parseRoute('/prs')).toEqual({ name: 'prs' })
  })
  it('opens the speed of the tests of every repository, and of the only one in the filter', () => {
    expect(parseRoute('/tests/speed')).toEqual({ name: 'profile' })
    expect(parseRoute('/tests/speed?var-repo=o/r')).toEqual({ name: 'profile', only: 'o/r' })
    expect(href({ name: 'profile' })).toBe('/tests/speed')
    expect(href({ name: 'profile', only: 'o/r' })).toBe('/tests/speed?var-repo=o/r')
  })

  it('keeps the list, the runs and the open test of the speed in the address, and nothing that is as usual', () => {
    const at = { name: 'profile', tab: 'failing', runs: '100', open: 'o/r internal/plan TestLarge' } as const
    expect(href(at)).toBe('/tests/speed?tab=failing&runs=100&open=o/r+internal/plan+TestLarge')
    expect(parseRoute(href(at))).toEqual(at)
    expect(href({ name: 'profile', tab: 'slowest', runs: '30' })).toBe('/tests/speed')
    expect(parseRoute('/tests/speed?tab=else&runs=7')).toEqual({ name: 'profile' })
  })

  it('opens the flaky tests of every repository, and of the only one in the filter', () => {
    expect(parseRoute('/tests/flaky')).toEqual({ name: 'flaky' })
    expect(parseRoute('/tests/flaky?var-repo=o/r')).toEqual({ name: 'flaky', only: 'o/r' })
    expect(parseRoute('/tests/flaky?var-repo=o/r&var-repo=o/s')).toEqual({ name: 'flaky' })
    expect(href({ name: 'flaky' })).toBe('/tests/flaky')
    expect(href({ name: 'flaky', only: 'o/r' })).toBe('/tests/flaky?var-repo=o/r')
  })

  it('keeps the list and the open test of the flaky tests in the address', () => {
    const at = { name: 'flaky', only: 'o/r', tab: 'quarantined', open: 'o/r pkg/net TestRetry' } as const
    expect(href(at)).toBe('/tests/flaky?tab=quarantined&open=o/r+pkg/net+TestRetry&var-repo=o/r')
    expect(parseRoute(href(at))).toEqual(at)
    expect(href({ name: 'flaky', tab: 'flaky' })).toBe('/tests/flaky')
    expect(parseRoute('/tests/flaky?tab=else')).toEqual({ name: 'flaky' })
  })
  it('opens the runs of every repository for /runs and the old /pipelines with no repository', () => {
    expect(parseRoute('/runs')).toEqual({ name: 'runs' })
    expect(parseRoute('/pipelines')).toEqual({ name: 'runs' })
    expect(parseRoute('/r/o/r/runs')).toEqual({ name: 'repo', repo: 'o/r', tab: 'runs' })
    expect(parseRoute('/r/o/r/pipelines')).toEqual({ name: 'repo', repo: 'o/r', tab: 'runs' })
  })
  it('opens Insights and Logs for every repository, never one repository', () => {
    expect(parseRoute('/failures')).toEqual({ name: 'failures' })
    expect(href({ name: 'failures' })).toBe('/failures')
    for (const tab of ['insights', 'logs'] as const) {
      expect(parseRoute(`/${tab}`)).toEqual({ name: 'pick', tab })
      expect(href({ name: 'pick', tab })).toBe(`/${tab}`)
    }
  })
  it('keeps the filters of a fleet page in its address', () => {
    for (const at of [
      '/insights?severity=high&new=1',
      '/failures?kind=test',
      '/prs?state=ready',
      '/repos?health=failing&sort=runs',
    ]) {
      expect(href(parseRoute(at))).toBe(at)
      expect(canonicalPlace(at)).toBe(at)
    }
    expect(parseRoute('/insights?new=1')).toEqual({ name: 'pick', tab: 'insights', query: 'new=1' })
    expect(parseRoute('/pulls?state=ready')).toEqual({ name: 'prs', query: 'state=ready' })
    expect(parseRoute('/failures/o/r?kind=test')).toEqual({ name: 'repo', repo: 'o/r', tab: 'failures' })
  })
  it('never lands a sidebar page on a repository when the address has none', () => {
    for (const at of ['/insights', '/failures', '/logs', '/trends', '/pipelines', '/prs', '/runs'])
      expect(repoOf(parseRoute(at))).toBeNull()
  })
})

describe('the results of the test suites', () => {
  it('open the fleet for the bare address and never a repository, whatever tab it asks for', () => {
    expect(parseRoute('/tests')).toEqual({ name: 'e2e' })
    expect(href({ name: 'e2e' })).toBe('/tests')
    for (const at of ['/tests', '/tests/', ...e2eTabs.map((t) => `/tests?tab=${t}`)])
      expect(repoOf(parseRoute(at)), at).toBeNull()
  })

  it('round-trip each section, for the fleet and for a repository, and write nothing for the overview', () => {
    expect(href({ name: 'e2e', only: 'o/r', tab: 'overview' })).toBe('/tests?var-repo=o/r')
    for (const tab of e2eTabs.filter((t) => t !== 'overview'))
      for (const scope of [{}, { only: 'o/r' }]) {
        const route: Route = { name: 'e2e', ...scope, tab }
        expect(parseRoute(href(route))).toEqual(route)
      }
  })

  it('round-trip every filter in every section, and write no empty one', () => {
    const filters: ResultFilter = {
      framework: 'go',
      branch: 'feat/a b&c',
      project: 'chrome',
      tag: '@smoke',
      os: 'linux',
      actor: 'ana',
    }
    for (const tab of e2eTabs) {
      const route: Route = { name: 'e2e', only: 'o/r', ...(tab === 'overview' ? {} : { tab }), ...filters }
      expect(parseRoute(href(route)), tab).toEqual(route)
    }
    expect(href({ name: 'e2e', framework: '', branch: 'main' })).toBe('/tests?branch=main')
  })

  it('keep a file and a text for the lists of tests only, and a band for the flaky ones', () => {
    const narrowed = { spec: 'tests/a b&c.spec.ts', q: 'pays by' }
    for (const tab of ['tests', 'failing', 'flaky', 'slowest'] as const) {
      const route: Route = { name: 'e2e', only: 'o/r', tab, ...narrowed }
      expect(parseRoute(href(route)), tab).toEqual(route)
    }
    expect(href({ name: 'e2e', tab: 'runs', ...narrowed, severity: 'often' })).toBe('/tests?tab=runs')
    expect(parseRoute('/tests?tab=specs&spec=a.ts&q=x')).toEqual({ name: 'e2e', tab: 'specs' })
    const often: Route = { name: 'e2e', tab: 'flaky', severity: 'often' }
    expect(parseRoute(href(often))).toEqual(often)
    expect(parseRoute('/tests?tab=tests&severity=often')).toEqual({ name: 'e2e', tab: 'tests' })
    expect(parseRoute('/tests?tab=flaky&severity=always')).toEqual({ name: 'e2e', tab: 'flaky' })
  })

  it('keep the row that is open in a list of tests or of errors, with the name of its repository', () => {
    for (const tab of ['tests', 'failing', 'flaky', 'slowest', 'errors'] as const) {
      const route: Route = { name: 'e2e', tab, open: 'o/r/ab12' }
      expect(parseRoute(href(route)), tab).toEqual(route)
    }
    expect(parseRoute('/tests?tab=runs&open=o/r/ab12')).toEqual({ name: 'e2e', tab: 'runs' })
  })

  it('keep what the panels of the overview show, and drop it in every list', () => {
    const route: Route = { name: 'e2e', only: 'o/r', top: 'flaky', chart: 'size' }
    expect(href(route)).toBe('/tests?top=flaky&chart=size&var-repo=o/r')
    expect(parseRoute(href(route))).toEqual(route)
    expect(parseRoute('/tests?top=all&chart=pie')).toEqual({ name: 'e2e' })
    expect(parseRoute('/tests?tab=runs&top=flaky&chart=size')).toEqual({ name: 'e2e', tab: 'runs' })
  })

  it('open what an address of one repository named without it', () => {
    const errors = { name: 'e2e', only: 'o/r', tab: 'errors' }
    expect(parseRoute('/tests/results/o/r?tab=errors&error=ab12')).toEqual({ ...errors, open: 'o/r/ab12' })
    expect(parseRoute('/tests/results/o/r?tab=errors&open=ab12')).toEqual({ ...errors, open: 'o/r/ab12' })
    expect(parseRoute('/tests?tab=errors&error=ab12')).toEqual({ name: 'e2e', tab: 'errors' })
    expect(parseRoute('/tests/results/o/r?tab=tests&error=ab12')).toEqual({ ...errors, tab: 'tests' })
  })

  it('round-trip the history of one test', () => {
    const route: Route = { name: 'e2e', repo: 'o/r', test: 'ab12' }
    expect(href(route)).toBe('/tests/results/o/r/test/ab12')
    expect(parseRoute(href(route))).toEqual(route)
  })

  it('ignore a section they do not know and refuse an address that names no page', () => {
    expect(parseRoute('/tests?tab=nope')).toEqual({ name: 'e2e' })
    for (const at of [
      '/tests/nope',
      '/tests/results/o',
      '/tests/results/o/r/nope',
      '/tests/results/o/r/test',
      '/tests/results/o/r/test/a/b',
      '/e2e/o',
    ]) {
      expect(parseRoute(at).name, at).toBe('notfound')
      expect(canonicalPlace(at), at).toBe(at)
    }
  })

  it('still open from every address they had before, and move to the new one', () => {
    const moved: [string, string][] = [
      ['/e2e', '/tests'],
      ['/e2e?tab=flaky', '/tests?tab=flaky'],
      ['/e2e/o/r', '/tests?var-repo=o/r'],
      ['/e2e/o/r?tab=tests&spec=a.spec.ts', '/tests?tab=tests&spec=a.spec.ts&var-repo=o/r'],
      ['/e2e/o/r?tab=errors&error=ab12', '/tests?tab=errors&open=o/r/ab12&var-repo=o/r'],
      ['/e2e/o/r/test/ab12', '/tests/results/o/r/test/ab12'],
      ['/flaky', '/tests/flaky'],
      ['/flaky/o/r', '/tests/flaky?var-repo=o/r'],
      ['/profile', '/tests/speed'],
      ['/profile/o/r', '/tests/speed?var-repo=o/r'],
      ['/interface', '/tests/interface'],
      ['/interface/o/r', '/tests/interface?var-repo=o/r'],
      ['/tests/results', '/tests'],
      ['/tests/results/o/r', '/tests?var-repo=o/r'],
      ['/tests/results/o/r?tab=flaky&open=ab12', '/tests?tab=flaky&open=o/r/ab12&var-repo=o/r'],
      ['/tests/flaky/o/r?tab=quarantined', '/tests/flaky?tab=quarantined&var-repo=o/r'],
      ['/tests/speed/o/r?runs=100', '/tests/speed?runs=100&var-repo=o/r'],
      ['/tests/interface/o/r', '/tests/interface?var-repo=o/r'],
    ]
    for (const [old, now] of moved) {
      expect(canonicalPlace(old), old).toBe(now)
      expect(parseRoute(old), old).toEqual(parseRoute(now))
      expect(canonicalPlace(now), now).toBe(now)
    }
  })
})

describe('the Tests tab of a run', () => {
  const run = { name: 'run', repo: 'o/r', id: 9, attempt: 1, tab: 'tests' } as const

  it('round-trips the source, the view, every filter and the open attempt of a test', () => {
    const states: TestsFocus[] = [
      { tool: 'cypress' },
      { tool: 'playwright', view: 'timeline' },
      {
        view: 'tests',
        outcome: ['failed', 'flaky'],
        project: ['chromium'],
        spec: ['tests/a, b.spec.ts', 'tests/c&d.spec.ts'],
        tag: ['@smoke'],
        q: 'pays with 50% off',
      },
      { test: 'ab12' },
      { outcome: ['failed'], test: 'ab12', retry: 0 },
    ]
    for (const tests of states) {
      const route: Route = { ...run, tests }
      expect(parseRoute(href(route))).toEqual(route)
    }
  })

  it('opens on its default view when the address asks for nothing or for something unknown', () => {
    expect(parseRoute('/run/o/r/9/1?tab=tests')).toEqual(run)
    expect(parseRoute('/run/o/r/9/1?tab=tests&view=nope&outcome=&q=')).toEqual(run)
  })

  it('drops an attempt without its test and one that is not a small whole number', () => {
    expect(parseRoute('/run/o/r/9/1?tab=tests&retry=1')).toEqual(run)
    for (const retry of ['-1', '1.5', 'x', '1000', ''])
      expect(parseRoute(`/run/o/r/9/1?tab=tests&test=a&retry=${retry}`)).toEqual({
        ...run,
        tests: { test: 'a' },
      })
  })

  it('reads and writes its filters on this tab only', () => {
    expect(parseRoute('/run/o/r/9/1?tab=jobs&outcome=failed&test=a')).toEqual({ ...run, tab: 'jobs' })
    expect(href({ ...run, tab: 'jobs', tests: { q: 'x' } })).toBe('/run/o/r/9/1?tab=jobs')
  })
})

describe('alerting', () => {
  it('reads each tab and defaults to the rules', () => {
    expect(parseRoute('/alerting')).toEqual({ name: 'alerting', tab: 'rules' })
    expect(parseRoute('/alerting/rules')).toEqual({ name: 'alerting', tab: 'rules' })
    expect(parseRoute('/alerting/sinks')).toEqual({ name: 'alerting', tab: 'sinks' })
    expect(parseRoute('/alerting/lately')).toEqual({ name: 'alerting', tab: 'lately' })
    expect(parseRoute('/alerting/thresholds')).toEqual({ name: 'settings', tab: 'detectors' })
    expect(parseRoute('/alerting/nowhere')).toEqual({ name: 'alerting', tab: 'rules' })
  })
})

describe('settings', () => {
  it('reads each tab and keeps the bare page for the first one', () => {
    expect(parseRoute('/settings')).toEqual({ name: 'settings' })
    expect(parseRoute('/settings/detectors')).toEqual({ name: 'settings', tab: 'detectors' })
    expect(parseRoute('/settings/tokens')).toEqual({ name: 'settings', tab: 'tokens' })
    expect(parseRoute('/settings/nowhere')).toEqual({ name: 'settings' })
  })
})

describe('run focus', () => {
  it('reads the tab, the job, the log position and the pane of a run route', () => {
    expect(parseRoute('/run/o/r/9/1?tab=jobs&job=44&pane=logs')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'jobs',
      job: 44,
      pane: 'logs',
    })
    expect(parseRoute('/run/o/r/9/1?job=44&step=2&line=88')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      job: 44,
      step: 2,
      line: 88,
    })
  })
  it('drops a tab or a pane it does not know', () => {
    expect(parseRoute('/run/o/r/9/1?tab=nope&pane=nope')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
    })
  })
})

describe('view state in the address', () => {
  it('reads the shard groups of a run', () => {
    expect(parseRoute('/run/o/r/9/1?tab=graph&open=a&open=b&shut=c')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'graph',
      open: ['a', 'b'],
      shut: ['c'],
    })
  })
  it('opens the canvas for an old canvas address, ignoring the view and node it carried', () => {
    expect(parseRoute('/run/o/r/9/1?tab=pipeline&view=canvas&node=grp%3Atest')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'canvas',
    })
    expect(parseRoute('/run/o/r/9/1?view=canvas')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
    })
  })
  it('reads the pull request filter of the prs tab only', () => {
    expect(parseRoute('/r/o/r/prs?state=closed')).toEqual({
      name: 'repo',
      repo: 'o/r',
      tab: 'prs',
      state: 'closed',
    })
    expect(parseRoute('/r/o/r/prs?state=nope')).toEqual({ name: 'repo', repo: 'o/r', tab: 'prs' })
    expect(parseRoute('/r/o/r/logs?state=closed')).toEqual({ name: 'repo', repo: 'o/r', tab: 'logs' })
  })
  it('keeps the selected workflow and its view in the address of the workflows tab', () => {
    const wf = '.github/workflows/ci.yml'
    const link = href({ name: 'repo', repo: 'o/r', tab: 'workflows', workflow: wf, view: 'file' })
    expect(link).toBe('/r/o/r/workflows?wf=.github%2Fworkflows%2Fci.yml&view=file')
    expect(parseRoute(link)).toEqual({
      name: 'repo',
      repo: 'o/r',
      tab: 'workflows',
      workflow: wf,
      view: 'file',
    })
    expect(href({ name: 'repo', repo: 'o/r', tab: 'workflows', workflow: wf, view: 'runs' })).toBe(
      '/r/o/r/workflows?wf=.github%2Fworkflows%2Fci.yml',
    )
    expect(parseRoute('/r/o/r/workflows?view=file')).toEqual({ name: 'repo', repo: 'o/r', tab: 'workflows' })
    expect(parseRoute('/r/o/r/runs?wf=x')).toEqual({ name: 'repo', repo: 'o/r', tab: 'runs' })
  })

  it('writes the open list without a state', () => {
    expect(href({ name: 'repo', repo: 'o/r', tab: 'prs' })).toBe('/r/o/r/prs')
    expect(href({ name: 'repo', repo: 'o/r', tab: 'prs', state: 'all' })).toBe('/r/o/r/prs?state=all')
  })
})

describe('href', () => {
  it('round-trips the routes the app emits', () => {
    const routes: Route[] = [
      { name: 'run', repo: 'o/r', id: 5, attempt: 1 },
      { name: 'run', repo: 'o/r', id: 5, attempt: 1, job: 77 },
      { name: 'run', repo: 'o/r', id: 5, attempt: 1, tab: 'jobs', job: 77, pane: 'logs' },
      { name: 'run', repo: 'o/r', id: 5, attempt: 1, tab: 'failures', job: 77, step: 3, line: 120 },
      {
        name: 'run',
        repo: 'o/r',
        id: 5,
        attempt: 1,
        tab: 'graph',
        job: 7,
        step: 2,
        open: ['a', 'b c'],
        shut: ['d'],
      },
      { name: 'run', repo: 'o/r', id: 5, attempt: 1, tab: 'graph', open: ['grp:test'] },
      { name: 'repo', repo: 'o/r', tab: 'prs', state: 'closed' },
      { name: 'repo', repo: 'o/r', tab: 'prs', state: 'all' },
      { name: 'pr', repo: 'o/r', number: 3 },
      { name: 'overview' },
      { name: 'overview', tab: 'health' },
      { name: 'overview', tab: 'dashboard', board: 'release-week' },
      { name: 'overview', tab: 'dashboard', layout: 'r2*500*cost*500*wait', title: 'Costs & waits' },
      { name: 'repos' },
      { name: 'local' },
      { name: 'cost' },
      { name: 'settings' },
      { name: 'settings', tab: 'detectors' },
      { name: 'settings', tab: 'integrations', query: 'open=github' },
      ...settingsTabs.map((tab): Route => ({ name: 'settings', tab })),
      { name: 'prs' },
      { name: 'runs' },
      { name: 'failures' },
      ...(['insights', 'logs'] as const).map((tab): Route => ({ name: 'pick', tab })),
      { name: 'login' },
      { name: 'login', error: 'denied' },
      { name: 'login', error: 'login_failed', reason: 'level_too_low', provider: 'okta', request: 'a1B2' },
      { name: 'setup' },
      { name: 'setup', token: 'a1b2-c3' },
      { name: 'setup', token: 'a1b2-c3', error: 'github_refused' },
      { name: 'alerting', tab: 'rules' },
      { name: 'alerting', tab: 'sinks' },
      { name: 'alerting', tab: 'lately' },
      ...repoTabs.map((tab): Route => ({ name: 'repo', repo: 'o/r', tab })),
    ]
    for (const route of routes) expect(parseRoute(href(route))).toEqual(route)
  })
  it('writes the canonical form of an old route', () => {
    expect(href({ name: 'runs', repo: 'o/r' })).toBe('/r/o/r/runs')
    expect(href({ name: 'prs', repo: 'o/r' })).toBe('/r/o/r/prs')
    expect(href({ name: 'prs' })).toBe('/prs')
    expect(href({ name: 'runs' })).toBe('/runs')
    expect(href({ name: 'rules' })).toBe('/alerting/rules')
    expect(href({ name: 'sinks' })).toBe('/alerting/sinks')
    expect(href({ name: 'alerting' })).toBe('/alerting/rules')
  })
  it('writes the repository overview without a tab and a repository-less scope as the list', () => {
    expect(href({ name: 'repo', repo: 'o/r', tab: 'overview' })).toBe('/r/o/r')
    expect(href({ name: 'repo', repo: '', tab: 'trends' })).toBe('/repos')
  })
})

describe('isPage', () => {
  it('knows the pages of the app, those with an old name too', () => {
    for (const at of [
      '/',
      '/runs?status=failed',
      '/r/o/r',
      '/run/o/r/5/1?tab=jobs',
      '/pulls',
      '/admin/audit',
    ])
      expect(isPage(at), at).toBe(true)
  })

  it('takes no file, no answer of the server and no other address for one', () => {
    for (const at of [
      '',
      '#content',
      'runs',
      '/assets/index.js',
      '/api/runs',
      '/auth/login',
      '/badge/o/r.svg',
      '/nowhere',
      '//evil.example/runs',
      'https://evil.example/runs',
    ])
      expect(isPage(at), at).toBe(false)
  })
})

describe('the server', () => {
  const list = readFileSync(new URL('../../../internal/server/httpx/pages.go', import.meta.url), 'utf8')
  const served = [...list.matchAll(/"([a-z0-9-]+)": +true/g)].map(([, head]) => head ?? '')

  const pages: { [N in Exclude<Route['name'], 'notfound'>]: Extract<Route, { name: N }> } = {
    overview: { name: 'overview' },
    repos: { name: 'repos' },
    repo: { name: 'repo', repo: 'o/r', tab: 'runs' },
    run: { name: 'run', repo: 'o/r', id: 5, attempt: 1 },
    pr: { name: 'pr', repo: 'o/r', number: 3 },
    local: { name: 'local' },
    alerting: { name: 'alerting' },
    settings: { name: 'settings' },
    login: { name: 'login' },
    setup: { name: 'setup' },
    runs: { name: 'runs' },
    prs: { name: 'prs' },
    flaky: { name: 'flaky' },
    profile: { name: 'profile' },
    e2e: { name: 'e2e' },
    interface: { name: 'interface' },
    trends: { name: 'trends' },
    queue: { name: 'queue' },
    cost: { name: 'cost' },
    delivery: { name: 'delivery' },
    tuning: { name: 'tuning' },
    failures: { name: 'failures' },
    pick: { name: 'pick', tab: 'logs' },
    rules: { name: 'rules' },
    sinks: { name: 'sinks' },
  }

  it('answers the address of every page with the app', () => {
    for (const route of [...Object.values(pages), ...pickTabs.map((tab) => ({ name: 'pick' as const, tab }))])
      expect(['', ...served], route.name).toContain(href(route).split(/[/?]/)[1])
  })

  it('answers no address with the app that the app does not know', () => {
    for (const head of served)
      expect([`/${head}`, `/${head}/o/r`, `/${head}/o/r/1`].some(isPage), head).toBe(true)
  })
})

describe('repoOf and scopeRepoOf', () => {
  it('names the repository of a repository route', () => {
    expect(repoOf({ name: 'repo', repo: 'o/r', tab: 'logs' })).toBe('o/r')
    expect(repoOf({ name: 'pr', repo: 'o/r', number: 1 })).toBe('o/r')
    expect(repoOf({ name: 'overview' })).toBeNull()
  })
  it('opens a scope for a repository page only, not for a run or a pull request', () => {
    expect(scopeRepoOf({ name: 'repo', repo: 'o/r', tab: 'logs' })).toBe('o/r')
    expect(scopeRepoOf({ name: 'run', repo: 'o/r', id: 1, attempt: 1 })).toBeNull()
    expect(scopeRepoOf({ name: 'repos' })).toBeNull()
  })
})

describe('hostile addresses', () => {
  it.each(['/r/org/repo%', '/r/org/%E0%A4%A', '/run/o/r/%zz', '/%'])('does not throw on %s', (at) => {
    expect(() => parseRoute(at)).not.toThrow()
  })

  it.each(['/constructor', '/__proto__', '/toString', '/admin/constructor', '/admin/__proto__'])(
    'sends %s to the not found page',
    (at) => {
      expect(parseRoute(at).name).toBe(at.startsWith('/admin') ? 'overview' : 'notfound')
    },
  )

  it('keeps the raw part when decoding fails', () => {
    expect(parseRoute('/r/org/repo%')).toMatchObject({ name: 'repo', repo: 'org/repo%' })
  })
})

describe('run and pull request numbers', () => {
  it.each(['/run/o/r/0', '/run/o/r/-4', '/run/o/r/1e3', '/run/o/r/1.5', '/pr/o/r/0'])('refuses %s', (at) => {
    expect(parseRoute(at).name).toBe('notfound')
  })

  it('treats a negative attempt as the latest', () => {
    expect(parseRoute('/run/o/r/9/-2')).toMatchObject({ id: 9, attempt: 0 })
  })

  it('returns the same object for the same place', () => {
    expect(parseRoute('/run/o/r/9')).toBe(parseRoute('/run/o/r/9'))
  })
})

describe('link shortcuts', () => {
  it('point at the tabs they stand for', () => {
    expect(href({ name: 'runs', repo: 'o/r' })).toBe('/r/o/r/runs')
    expect(href({ name: 'sinks' })).toBe('/alerting/sinks')
  })
})

describe('canonicalPlace', () => {
  it('rewrites the links written before Pipelines became Runs', () => {
    expect(canonicalPlace('/pipelines')).toBe('/runs')
    expect(canonicalPlace('/pipelines/o/r')).toBe('/r/o/r/runs')
    expect(canonicalPlace('/r/o/r/pipelines')).toBe('/r/o/r/runs')
    expect(canonicalPlace('/runs/o/r')).toBe('/r/o/r/runs')
    expect(canonicalPlace('/trends/o/r')).toBe('/r/o/r/trends')
  })
  it('rewrites the Pipeline tab of a run to its canvas and keeps the rest of the focus', () => {
    expect(canonicalPlace('/run/o/r/9/1?tab=pipeline')).toBe('/run/o/r/9/1?tab=canvas')
    expect(canonicalPlace('/run/o/r/9/1?tab=pipeline&job=5&open=a')).toBe(
      '/run/o/r/9/1?tab=canvas&job=5&open=a',
    )
  })
  it('leaves a current link alone', () => {
    for (const at of [
      '/',
      '/runs',
      '/r/o/r/runs',
      '/r/o/r',
      '/run/o/r/9/1',
      '/run/o/r/9/1?tab=graph&job=5',
      '/run/o/r/9/1?tab=canvas&job=5&step=3',
      '/run/o/r/9/1?tab=jobs',
      '/trends?chart=rate&list=workflows&var-repo=o/r',
    ])
      expect(canonicalPlace(at)).toBe(at)
  })
  it('is a fixed point: a rewritten link is current', () => {
    for (const at of [
      '/pipelines',
      '/r/o/r/pipelines',
      '/run/o/r/9/1?tab=pipeline&job=5',
      '/queue?repo=o%2Fr&label=linux',
      '/trends?repo=o%2Fr&chart=rate',
    ])
      expect(canonicalPlace(canonicalPlace(at))).toBe(canonicalPlace(at))
  })
})

describe('runs filter in the address', () => {
  it('reads the status and the search of the fleet runs list', () => {
    expect(parseRoute('/runs?status=running&q=deploy')).toEqual({
      name: 'runs',
      status: 'running',
      q: 'deploy',
    })
    expect(parseRoute('/runs')).toEqual({ name: 'runs' })
  })
  it('reads the status and the search of the runs tab of a repository', () => {
    expect(parseRoute('/r/o/r/runs?status=failed')).toEqual({
      name: 'repo',
      repo: 'o/r',
      tab: 'runs',
      status: 'failed',
    })
  })
  it('ignores a status that is not one of the three', () => {
    expect(parseRoute('/runs?status=weird')).toEqual({ name: 'runs' })
  })
  it('round-trips through href, writing nothing for the unfiltered list', () => {
    const routes: Route[] = [
      { name: 'runs' },
      { name: 'runs', status: 'success' },
      { name: 'runs', status: 'failed', q: 'a b&c' },
      { name: 'repo', repo: 'o/r', tab: 'runs', q: 'nightly' },
    ]
    for (const route of routes) expect(parseRoute(href(route))).toEqual(route)
    expect(href({ name: 'runs' })).toBe('/runs')
    expect(href({ name: 'repo', repo: 'o/r', tab: 'runs' })).toBe('/r/o/r/runs')
  })
})
