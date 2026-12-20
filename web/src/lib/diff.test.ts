import { describe, expect, it } from 'vite-plus/test'
import { parsePatch, patchCounts } from './diff'

const patch = [
  '@@ -10,4 +10,5 @@ func main() {',
  ' keep',
  '-old line',
  '+new line',
  '+extra line',
  ' tail',
  '@@ -40 +41,2 @@',
  '-gone',
  '\\ No newline at end of file',
  '+here',
  '+there',
  '\\ No newline at end of file',
].join('\n')

describe('parsePatch', () => {
  it('numbers context, removed and added lines from the hunk headers', () => {
    const [first] = parsePatch(patch)
    expect(first?.header).toBe('@@ -10,4 +10,5 @@ func main() {')
    expect(first?.lines.map((l) => [l.kind, l.oldNo, l.newNo])).toEqual([
      ['ctx', 10, 10],
      ['del', 11, null],
      ['add', null, 11],
      ['add', null, 12],
      ['ctx', 12, 13],
    ])
  })

  it('restarts the numbering at every hunk and reads a header without a length', () => {
    const second = parsePatch(patch)[1]
    expect(second?.lines.map((l) => [l.kind, l.oldNo, l.newNo])).toEqual([
      ['del', 40, null],
      ['note', null, null],
      ['add', null, 41],
      ['add', null, 42],
      ['note', null, null],
    ])
  })

  it('keeps the no-newline marker as a note without consuming a line number', () => {
    const notes = parsePatch(patch).flatMap((h) => h.lines.filter((l) => l.kind === 'note'))
    expect(notes.map((n) => n.text)).toEqual(['No newline at end of file', 'No newline at end of file'])
  })

  it('treats an empty context row as an empty line and drops the trailing newline', () => {
    const [h] = parsePatch('@@ -1,2 +1,2 @@\n a\n\n')
    expect(h?.lines).toHaveLength(2)
    expect(h?.lines[1]).toEqual({ kind: 'ctx', text: '', oldNo: 2, newNo: 2 })
  })

  it('ignores text before the first hunk and returns nothing for an empty or binary patch', () => {
    expect(parsePatch('')).toEqual([])
    expect(parsePatch('Binary files differ')).toEqual([])
    expect(parsePatch('diff --git a b\n@@ -1 +1 @@\n+x')[0]?.lines).toHaveLength(1)
  })

  it('keeps a rename with a changed hunk numbered by the new file', () => {
    const [h] = parsePatch('@@ -3,1 +5,1 @@\n-a\n+b')
    expect(h?.lines.map((l) => [l.oldNo, l.newNo])).toEqual([
      [3, null],
      [null, 5],
    ])
  })
})

describe('patchCounts', () => {
  it('counts added and removed lines across hunks', () => {
    expect(patchCounts(parsePatch(patch))).toEqual({ added: 4, removed: 2 })
  })
})
