import { describe, expect, it } from 'vite-plus/test'
import {
  clashText,
  isEdited,
  isUnfinished,
  lineProblem,
  linesOf,
  noEdits,
  onTopOf,
  savedAs,
  savedText,
  withLine,
} from './lines'
import type { BindingRow } from './types'

const row = (over: Partial<BindingRow> = {}): BindingRow => ({
  provider: 'github',
  kind: 'github_team',
  value: 'acme/platform',
  role: 'admin',
  repos: [],
  withoutGitHub: false,
  ...over,
})

const saved = [row(), row({ kind: 'github_org', value: 'acme', role: 'viewer' })]

const nth = (lines: ReturnType<typeof linesOf>, i: number) => {
  const line = lines[i]
  if (!line) throw new Error('no such line')
  return line
}

describe('the lines of a draft', () => {
  it('keeps the numbers of the saved lines, by which the server names them', () => {
    const lines = linesOf(saved, { ...noEdits, added: [row({ value: 'acme/new' })] })
    expect(lines.map((l) => l.at)).toEqual([0, 1, 2])
    expect(savedAs(lines).map((b) => b.value)).toEqual(['acme/platform', 'acme', 'acme/new'])
  })

  it('counts a change once, and not at all when the value is the saved one again', () => {
    const line = nth(linesOf(saved, noEdits), 1)
    const changed = withLine(noEdits, line, row({ kind: 'github_org', value: 'acme', role: 'auditor' }))
    expect(linesOf(saved, changed).filter(isEdited)).toHaveLength(1)
    const back = withLine(
      changed,
      nth(linesOf(saved, changed), 1),
      row({ kind: 'github_org', value: 'acme', role: 'viewer' }),
    )
    expect(back).toEqual(noEdits)
  })

  it('keeps a removed line in view until it is saved', () => {
    const gone = withLine(noEdits, nth(linesOf(saved, noEdits), 0), null)
    const lines = linesOf(saved, gone)
    expect(lines[0]).toMatchObject({ at: 1, now: null })
    expect(savedAs(lines)).toEqual([saved[1]])
  })

  it('drops a new line at once', () => {
    const draft = { ...noEdits, added: [row({ value: 'a/b' }), row({ value: 'c/d' })] }
    expect(withLine(draft, nth(linesOf(saved, draft), 0), null).added.map((b) => b.value)).toEqual(['c/d'])
  })

  it('does not put a change on another line when somebody else changed the list', () => {
    const draft = withLine(noEdits, nth(linesOf(saved, noEdits), 1), null)
    const theirs = [row({ value: 'acme/first' }), ...saved]
    expect(linesOf(theirs, draft).filter((l) => l.now === null)).toMatchObject([{ at: 3 }])
    expect(linesOf([row()], draft).filter(isEdited)).toHaveLength(0)
  })

  it('knows a new line that nobody filled in from one that was emptied', () => {
    const draft = { ...noEdits, added: [row({ value: ' ' }), row({ value: 'acme/new' })] }
    const emptied = withLine(draft, nth(linesOf(saved, draft), 2), row({ value: '' }))
    expect(linesOf(saved, emptied).map(isUnfinished)).toEqual([true, false, false, false])
  })

  it('tells two equal lines apart', () => {
    const twice = [row(), row()]
    const draft = withLine(noEdits, nth(linesOf(twice, noEdits), 1), null)
    expect(linesOf(twice, draft).map((l) => l.now === null)).toEqual([false, true])
  })
})

describe('the draft after somebody else saved', () => {
  const changed = withLine(noEdits, nth(linesOf(saved, noEdits), 1), row({ value: 'acme/mine' }))
  const mine = { ...changed, added: [row({ value: 'acme/new' })] }

  it('stays on top of theirs while the line that was changed is still there', () => {
    const theirs = [row({ value: 'acme/first' }), ...saved]
    const { draft, lost } = onTopOf(saved, theirs, mine)
    expect(lost).toBe(0)
    expect(savedAs(linesOf(theirs, draft)).map((b) => b.value)).toEqual([
      'acme/first',
      'acme/platform',
      'acme/mine',
      'acme/new',
    ])
  })

  it('counts a change to a line that they changed too, keeps the rest and forgets that one for good', () => {
    const { draft, lost, at } = onTopOf(saved, [row()], mine)
    expect([lost, at]).toEqual([1, 0])
    expect(draft).toEqual({ edits: {}, added: mine.added })
    expect(linesOf(saved, draft).filter((l) => l.at > 0 && isEdited(l))).toHaveLength(0)
  })

  it('finds what their line says now about the same people', () => {
    const theirs = [
      row(),
      row({ value: 'acme/other' }),
      row({ kind: 'github_org', value: 'acme', role: 'auditor' }),
    ]
    expect(onTopOf(saved, theirs, mine)).toMatchObject({ lost: 1, at: 3 })
  })

  it('is told to the person in words', () => {
    expect(clashText(0)).toContain('Yours are kept')
    expect(clashText(1)).toContain('changed a line that you changed too')
    expect(clashText(2)).toContain('changed 2 lines that you changed too')
  })
})

describe('what a save says', () => {
  it.each([
    ['a change', 4, 0, 'Saved.'],
    ['one new line', 6, 1, 'Saved as line 6.'],
    ['several new lines', 7, 3, 'Saved as lines 5 to 7.'],
  ])('names the place of the new lines after %s', (_, total, added, text) => {
    expect(savedText(total, added)).toBe(
      `${text} People who are signed in get their new role within minutes.`,
    )
  })
})

describe('lineProblem', () => {
  const access = {
    providers: [{ id: 'github', kind: 'github', name: 'GitHub', url: '/auth/login/github' }],
    appReads: true,
  }
  it.each([
    ['nothing written', row({ value: ' ' }), 'value'],
    ['a team without its organization', row({ value: 'platform' }), 'value'],
    ['an organization with a slash', row({ kind: 'github_org', value: 'acme/x' }), 'value'],
    ['a whole address in place of a domain', row({ kind: 'email_domain', value: 'ana@acme.com' }), 'value'],
    ['a provider that is gone', row({ provider: 'okta' }), 'provider'],
    [
      'an opening without a repository',
      row({ kind: 'group', value: 'qa', role: 'viewer', withoutGitHub: true }),
      'opening',
    ],
  ])('refuses %s', (_name, line, at) => {
    expect(lineProblem(line, access)?.at).toBe(at)
  })

  it('is quiet for a line that is fine, and for one that goes', () => {
    expect(lineProblem(row(), access)).toBeNull()
    expect(lineProblem(null, access)).toBeNull()
  })
})
