import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { Highlighter } from '../../lib/highlight'
import { tokenize, languageOf } from '../../lib/highlight/tokenize'
import { FilesList, isOpen } from './PrFiles'
import { PrClosing, PrReviews } from './PrAside'
import type { PrContext, PrFile } from './types'

const highlighter: Highlighter = { languageOf, tokenize }

const file = (over: Partial<PrFile> = {}): PrFile => ({
  filename: 'internal/a.go',
  status: 'modified',
  additions: 1,
  deletions: 1,
  changes: 2,
  patch: '@@ -3,2 +3,2 @@\n keep\n-return old\n+return "new" // note',
  ...over,
})

const bare = (over: Partial<PrFile> = {}): PrFile => {
  const f = file(over)
  delete f.patch
  return f
}

const list = (
  files: PrFile[],
  overrides = new Map<string, boolean>(),
  h: Highlighter | null = highlighter,
): string =>
  renderToStaticMarkup(
    <FilesList
      files={files}
      truncated={false}
      prUrl="https://github.com/o/r/pull/7"
      overrides={overrides}
      onToggle={() => undefined}
      highlighter={h}
    />,
  )

describe('FilesList', () => {
  it('opens a short file with its diff, line numbers and colored tokens', () => {
    const html = list([file()])
    expect(html).toContain('aria-expanded="true"')
    expect(html).toContain('class="diff-no">3<')
    expect(html).toContain('diff-add')
    expect(html).toContain('diff-del')
    expect(html).toContain('<span class="syn syn-keyword">return</span>')
    expect(html).toContain('<span class="syn syn-string">&quot;new&quot;</span>')
    expect(html).toContain('<span class="syn syn-comment">// note</span>')
    expect(html).toContain('@@ -3,2 +3,2 @@')
    expect(html).toContain('+1')
    expect(html).toContain('−1')
  })

  it('keeps a long file collapsed with no diff in the page, and opens it when told to', () => {
    const long = file({ changes: 900, additions: 450, deletions: 450 })
    const shut = list([long])
    expect(shut).toContain('aria-expanded="false"')
    expect(shut).not.toContain('diff-row')
    const open = list([long], new Map([['internal/a.go', true]]))
    expect(open).toContain('aria-expanded="true"')
    expect(open).toContain('diff-row')
    expect(isOpen(long, new Map())).toBe(false)
    expect(isOpen(file(), new Map([['internal/a.go', false]]))).toBe(false)
  })

  it('shows a renamed file with its old path and no diff', () => {
    const html = list(
      [
        bare({
          status: 'renamed',
          filename: 'b.go',
          previous_filename: 'a.go',
          additions: 0,
          deletions: 0,
          changes: 0,
        }),
      ],
      new Map([['b.go', true]]),
    )
    expect(html).toContain('a.go')
    expect(html).toContain('b.go')
    expect(html).toContain('Renamed without changes')
  })

  it('says a binary file has nothing to compare and links to the provider', () => {
    const html = list(
      [bare({ filename: 'logo.png', additions: 0, deletions: 0, changes: 0 })],
      new Map([['logo.png', true]]),
    )
    expect(html).toContain('Binary file')
    expect(html).toContain('href="https://github.com/o/r/pull/7/files"')
  })

  it('warns when a diff was cut and when the file list was', () => {
    const html = renderToStaticMarkup(
      <FilesList
        files={[file({ patch_truncated: true })]}
        truncated
        prUrl="https://github.com/o/r/pull/7"
        overrides={new Map()}
        onToggle={() => undefined}
        highlighter={highlighter}
      />,
    )
    expect(html).toContain('This diff is long and is cut here.')
    expect(html).toContain('Only the first 1 files are shown.')
  })

  it('shows the plain text before the highlighter loads', () => {
    const html = list([file()], new Map(), null)
    expect(html).toContain('return old')
    expect(html).not.toContain('syn-')
  })

  it('never turns a diff line into markup', () => {
    const html = list([
      file({
        filename: 'x.html',
        patch: '@@ -1 +1 @@\n+<script>alert("x")</script><img src=x onerror=alert(1)>',
      }),
    ])
    expect(html).not.toContain('<script')
    expect(html).not.toContain('<img')
    expect(html).toContain('&lt;script')
  })

  it('names an empty pull request', () => {
    expect(list([])).toContain('changes no files')
  })
})

const context = (over: Partial<PrContext> = {}): PrContext => ({
  available: true,
  review_decision: 'CHANGES_REQUESTED',
  merge_state: 'BLOCKED',
  mergeable: 'MERGEABLE',
  closing: [
    { number: 12, title: 'Crash <b>on</b> save', state: 'OPEN', url: 'https://github.com/o/r/issues/12' },
  ],
  reviews: [
    { author: 'amy', state: 'APPROVED' },
    { author: 'bob', state: 'CHANGES_REQUESTED' },
  ],
  ...over,
})

const noDecision = (): PrContext => {
  const c = context({ reviews: [] })
  delete c.review_decision
  return c
}

describe('PrReviews', () => {
  it('shows the decision, the merge state and each reviewer', () => {
    const html = renderToStaticMarkup(<PrReviews context={context()} />)
    expect(html).toContain('Changes requested')
    expect(html).toContain('Blocked by a rule')
    expect(html).toContain('amy')
    expect(html).toContain('requested changes')
  })
  it('says so when there are no reviews, or when the host could not answer', () => {
    expect(renderToStaticMarkup(<PrReviews context={noDecision()} />)).toContain('No reviews yet.')
    expect(renderToStaticMarkup(<PrReviews context={context({ available: false })} />)).toContain(
      'Review state unavailable',
    )
  })
})

describe('PrClosing', () => {
  it('links each closing issue with its state, as text', () => {
    const html = renderToStaticMarkup(<PrClosing context={context()} />)
    expect(html).toContain('href="https://github.com/o/r/issues/12"')
    expect(html).toContain('#12 Crash &lt;b&gt;on&lt;/b&gt; save')
    expect(html).toContain('>open<')
    expect(html).toContain('Closes')
  })
  it('refuses a link that is not http', () => {
    const html = renderToStaticMarkup(
      <PrClosing
        context={context({
          closing: [{ number: 1, title: 't', state: 'CLOSED', url: 'javascript:alert(1)' }],
        })}
      />,
    )
    expect(html).not.toContain('javascript:')
    expect(html).toContain('>closed<')
  })
  it('explains how to link an issue when there is none', () => {
    expect(renderToStaticMarkup(<PrClosing context={context({ closing: [] })} />)).toContain(
      'No linked issues',
    )
  })
})
