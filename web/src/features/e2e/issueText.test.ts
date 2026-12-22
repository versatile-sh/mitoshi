import { describe, expect, it } from 'vite-plus/test'
import {
  githubIssue,
  issueError,
  issueMarkdown,
  jiraIssue,
  LONGEST_ADDRESS,
  sharedPage,
  type IssueFacts,
} from './issueText'
import { attempt, e2eTest } from './testData'
import type { E2EError, PastResult, TestStat } from './types'

const sha = (letter: string): string => letter.repeat(40)

const failure = (over: Partial<E2EError> = {}): E2EError => ({
  message: 'Error: expect(locator).toHaveText(expected) failed\n\nExpected: "Paid"\nReceived: "Declined"',
  stack: '',
  snippet: '',
  file: 'tests/checkout.spec.ts',
  line: 52,
  ...over,
})

const first: PastResult = {
  run_id: 120,
  run_attempt: 1,
  run_number: 120,
  workflow: 'e2e',
  branch: 'main',
  sha: sha('b'),
  at: '2026-12-18T09:00:00Z',
  outcome: 'failed',
  duration_ms: 10,
  retries: 0,
}

const stat = (over: Partial<TestStat> = {}): TestStat => ({
  id: 'a',
  repo: 'acme/shop',
  framework: 'playwright',
  spec: 'tests/checkout.spec.ts',
  project: 'chromium',
  title_path: ['Checkout', 'pays'],
  runs: 40,
  failed: 7,
  skipped: 0,
  flaky: 0,
  failure_rate: 0.175,
  flaky_rate: 0,
  p50_ms: 10,
  p95_ms: 10,
  last_outcome: 'failed',
  last_at: '',
  last_run_id: 128,
  last_run_attempt: 1,
  quarantined: false,
  mixed_commits: 0,
  broken: true,
  ...over,
})

const facts = (over: Partial<IssueFacts> = {}): IssueFacts => ({
  run: {
    repo: 'acme/shop',
    workflow: 'e2e',
    number: 128,
    branch: 'main',
    sha: sha('a'),
    url: 'https://github.com/acme/shop/actions/runs/128',
  },
  test: e2eTest({
    outcome: 'failed',
    spec: 'tests/checkout.spec.ts',
    line: 41,
    title_path: ['Checkout', 'pays'],
  }),
  error: failure(),
  history: { first_failing: first, test: stat() },
  page: 'https://ci.example.com/#/run/acme/shop/128?tab=tests&test=a',
  ...over,
})

const jira = { site: 'https://jira.example.com/tracker', project: 10000, issue_type: 10004 }

const github = (f: IssueFacts) => {
  const url = new URL(githubIssue(f))
  return { url, title: url.searchParams.get('title') ?? '', body: url.searchParams.get('body') ?? '' }
}

const toJira = (f: IssueFacts) => {
  const url = new URL(jiraIssue(f, jira))
  return { url, text: url.searchParams.get('description') ?? '' }
}

const outsideOfCode = (markdown: string): string =>
  markdown
    .replace(/^(`{3,})text\n[\s\S]*?\n\1$/gm, '[block]')
    .replace(/(?<!`)(`+)(?!`)[\s\S]*?(?<!`)\1(?!`)/g, '[code]')

const encoded = (address: string): number => encodeURIComponent(address).length

describe('a new issue on GitHub', () => {
  it('opens the form of the repository with everything the issue needs', () => {
    const { url, title, body } = github(facts())
    expect(url.origin + url.pathname).toBe('https://github.com/acme/shop/issues/new')
    expect([...url.searchParams.keys()]).toEqual(['title', 'body'])
    expect(title).toBe('Browser test fails: Checkout › pays')
    expect(body).toBe(
      [
        'The browser test `Checkout › pays` failed.',
        '',
        '- Spec: `tests/checkout.spec.ts:41`',
        '- Project: `chromium`',
        '- Workflow: `e2e #128`',
        '- Branch: `main`',
        `- Commit: ${sha('a')}`,
        `- Failing since: ${sha('b')} on \`main\`, 2026-12-18, \`e2e #120\``,
        '- How often: failed in 7 of its last 40 runs',
        '- Run: https://github.com/acme/shop/actions/runs/128',
        '- Test in Mitoshi: https://ci.example.com/#/run/acme/shop/128?tab=tests&test=a',
        '',
        'The error, thrown at `tests/checkout.spec.ts:52`:',
        '',
        '```text',
        failure().message,
        '```',
      ].join('\n'),
    )
  })

  it('leaves out what is not known instead of writing a zero', () => {
    const { body } = github(
      facts({ run: { repo: 'acme/shop' }, history: undefined, error: undefined, page: '' }),
    )
    expect(body).toBe(
      [
        'The browser test `Checkout › pays` failed.',
        '',
        '- Spec: `tests/checkout.spec.ts:41`',
        '- Project: `chromium`',
      ].join('\n'),
    )
    const once = github(facts({ history: { first_failing: null, test: stat({ runs: 1, failed: 1 }) } })).body
    expect(once).toContain('- How often: no other run of it is stored')
    expect(once).not.toContain('Failing since')
  })

  it('calls a test that passed on a retry flaky', () => {
    const { title, body } = github(
      facts({
        test: e2eTest({ outcome: 'flaky', title_path: ['pays'] }),
        history: { first_failing: null, test: stat({ failed: 1, flaky: 9 }) },
      }),
    )
    expect(title).toBe('Flaky browser test: pays')
    expect(body).toContain('failed and then passed on a retry of the same run.')
    expect(body).toContain('failed in 1 of its last 40 runs, passed on a retry in 9 of them')
  })

  it('keeps every text that comes from CI inside code', () => {
    const hostile = 'x` @octocat <img src=x> ![p](https://evil.example/p.png) ``` #1 `'
    const { title, body } = github(
      facts({
        run: { repo: 'acme/shop', workflow: hostile, number: 1, branch: hostile, url: 'javascript:alert(1)' },
        test: e2eTest({
          outcome: 'failed',
          spec: hostile,
          project: hostile,
          title_path: [`${hostile}\n\n@octocat`, '\u001b[31mred\u001b[39m'],
        }),
        error: failure({
          message: `\u001b[2mlook\u001b[22m\n\`\`\`\n@octocat\n\`\`\`\`\n${hostile}`,
          file: hostile,
        }),
        history: { first_failing: { ...first, branch: hostile, workflow: hostile }, test: stat() },
      }),
    )
    const outside = outsideOfCode(body)
    expect(outside).not.toMatch(/octocat|evil|<img|javascript|#1/)
    expect(outside.match(/\[block\]/g)).toHaveLength(1)
    expect(body).not.toContain('\u001b')
    expect(title).not.toContain('\n')
    expect(title).not.toContain('\u001b')
    expect(title).toContain('red')
  })

  it('says how much of a long error it carries', () => {
    const lines = Array.from({ length: 90 }, (_, i) => `line ${i + 1}`)
    const { body } = github(facts({ error: failure({ message: lines.join('\n') }) }))
    expect(body).toContain(
      'The first 20 of the 90 lines of the error, thrown at `tests/checkout.spec.ts:52`. The run has the rest:',
    )
    expect(body).toContain('line 20\n```')
    const oneLong = github(facts({ error: failure({ message: 'x'.repeat(9000), file: '' }) })).body
    expect(oneLong).toContain('The start of the error. The run has the rest:')
    expect(oneLong).toMatch(/xxx…\n```$/)
  })
})

const endless = (letter: string): IssueFacts => {
  const text = letter.repeat(3000)
  return facts({
    run: {
      repo: `${'o'.repeat(39)}/${'r'.repeat(100)}`,
      workflow: text,
      number: 123456,
      branch: text,
      sha: sha('a'),
      url: `https://github.com/${'o'.repeat(39)}/${'r'.repeat(100)}/actions/runs/12345678901`,
    },
    test: e2eTest({ outcome: 'flaky', spec: text, project: text, title_path: [text, text], line: 99999 }),
    error: failure({ message: `${text}\n`.repeat(50), file: text }),
    history: {
      first_failing: { ...first, branch: text, workflow: text },
      test: stat({ runs: 1000, failed: 999, flaky: 999 }),
    },
    page: `https://ci.example.com/mitoshi/#/run/${'o'.repeat(39)}/${'r'.repeat(100)}/12345678901?tab=tests&test=${'a'.repeat(32)}`,
  })
}

describe('the length of the address', () => {
  it.each([
    ['letters', 'x'],
    ['spaces and signs', ' `%'],
    ['line ends', 'a\n'],
    ['Chinese', '支'],
    ['emoji', '👩‍👩‍👧'],
  ])('stays short enough to survive a login, also with %s without an end', (_, letter) => {
    const f = endless(letter)
    for (const address of [githubIssue(f), jiraIssue(f, jira)]) {
      expect(encoded(address)).toBeLessThanOrEqual(LONGEST_ADDRESS)
      expect(address).not.toContain('%EF%BF%BD')
      const text =
        new URL(address).searchParams.get('body') ?? new URL(address).searchParams.get('description')
      expect(text).toContain('The names that end with … were cut to fit here.')
      expect(text).toMatch(/of the error|The start of the error|The error/)
    }
  })

  it('counts the lines of an error it has no room for', () => {
    const f = endless('\u652f')
    const without = { ...f, error: failure({ message: 'one\ntwo', file: '' }) }
    expect(github(without).body).toContain('The error has 2 lines. The run has it.')
    expect(github(f).body).toMatch(/The error, thrown at `[^`]+`, has 50 lines\. The run has it\./)
  })

  it('cuts the error before the names', () => {
    const f = facts({ error: failure({ message: '"é"\n'.repeat(400) }) })
    const { body } = github(f)
    expect(body).toMatch(/The first \d+ of the 400 lines of the error/)
    expect(body).toContain('`Checkout › pays`')
    expect(body).not.toContain('were cut')
  })

  it('leaves the text for the clipboard as long as an issue needs', () => {
    const message = Array.from({ length: 50 }, (_, i) => `line ${i + 1} ${'é'.repeat(40)}`).join('\n')
    const text = issueMarkdown(facts({ error: failure({ message }) }))
    expect(text.startsWith('# Browser test fails: Checkout › pays\n\nThe browser test')).toBe(true)
    expect(text).toContain(message)
  })
})

describe('a new issue in Jira', () => {
  it('opens the create form of the project on the site, under its path', () => {
    const { url, text } = toJira(facts())
    expect(url.origin + url.pathname).toBe(
      'https://jira.example.com/tracker/secure/CreateIssueDetails!init.jspa',
    )
    expect(url.searchParams.get('pid')).toBe('10000')
    expect(url.searchParams.get('issuetype')).toBe('10004')
    expect(url.searchParams.get('summary')).toBe('Browser test fails: Checkout › pays')
    expect(text.split('\n')).toEqual([
      '{noformat}',
      'The browser test Checkout › pays failed.',
      'Spec: tests/checkout.spec.ts:41',
      'Project: chromium',
      'Workflow: e2e #128',
      'Branch: main',
      `Commit: ${sha('a')}`,
      `Failing since: ${sha('b')} on main, 2026-12-18, e2e #120`,
      'How often: failed in 7 of its last 40 runs',
      '',
      'The error, thrown at tests/checkout.spec.ts:52:',
      ...failure().message.split('\n'),
      '{noformat}',
      'Run: https://github.com/acme/shop/actions/runs/128',
      'Test in Mitoshi: https://ci.example.com/#/run/acme/shop/128?tab=tests&test=a',
    ])
  })

  it('does not let the text of a test end its own block', () => {
    const { text } = toJira(
      facts({
        test: e2eTest({ outcome: 'failed', title_path: ['{noformat}[~admin]'] }),
        error: failure({ message: 'a {NoFormat} b { noformat:title=x} [~admin]' }),
      }),
    )
    expect(text.match(/\{noformat/gi)).toHaveLength(2)
    expect(text.slice(text.lastIndexOf('{noformat}'))).not.toContain('admin')
  })
})

describe('what surrounds the text', () => {
  it('takes the first error of the last attempt that has one', () => {
    const early = failure({ message: 'early' })
    const late = failure({ message: 'late' })
    expect(issueError([attempt({ errors: [early] }), attempt({ errors: [late, early] }), attempt()])).toBe(
      late,
    )
    expect(issueError([attempt()])).toBeUndefined()
  })

  it('links the test only where others can open it', () => {
    const run = { repo: 'acme/shop', id: 128, attempt: 1 }
    const at = (origin: string) => {
      const u = new URL(origin)
      return sharedPage(run, 'ab12', { origin: u.origin, pathname: '/ci/', hostname: u.hostname })
    }
    expect(at('https://ci.example.com')).toBe(
      'https://ci.example.com/ci/#/run/acme/shop/128/1?tab=tests&test=ab12',
    )
    for (const local of ['http://localhost:7788', 'http://127.0.0.1:7788', 'http://[::1]:7788'])
      expect(at(local)).toBe('')
  })
})
