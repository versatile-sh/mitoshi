import { describe, expect, it } from 'vite-plus/test'
import type { Annotation } from '../diagnosis/types'
import {
  anchorNotes,
  breaksOf,
  buildRows,
  marksOf,
  nextIn,
  offsetsOf,
  rowAt,
  scrollFor,
  searchLines,
  seenAt,
  type Hold,
  type Metrics,
} from './layout'
import { parseLog } from './parse'
import type { LogLine, ParsedLog } from './types'

const note = (over: Partial<Annotation>): Annotation => ({
  job_id: 1,
  level: 'warning',
  message: 'm',
  ...over,
})

const pieces = (text: string, cpl: number): string[] => {
  const cuts = [0, ...breaksOf(text, cpl), text.length]
  return cuts.slice(0, -1).map((from, i) => text.slice(from, cuts[i + 1]))
}

describe('breaksOf', () => {
  it('turns a long line after the last whole word that fits', () => {
    expect(pieces('got three want two', 10)).toEqual(['got three ', 'want two'])
  })

  it('lets the space that ends a line hang over it, so that a word that just fits stays', () => {
    expect(pieces('0123456789 next', 10)).toEqual(['0123456789 ', 'next'])
  })

  it('cuts a word that is wider than the line', () => {
    expect(pieces('abcdefghijkl', 5)).toEqual(['abcde', 'fghij', 'kl'])
  })

  it('leaves a line that fits alone', () => {
    expect(breaksOf('0123456789', 10)).toEqual([])
  })
})

describe('anchorNotes', () => {
  const { lines } = parseLog('cmd/plan.go:12: unused variable\nok\n')

  it('drops a note the log already says', () => {
    const { anchored, loose } = anchorNotes(lines, [note({ message: 'unused variable' })])
    expect(anchored.size + loose.length).toBe(0)
  })

  it('puts a note under the line that names its file', () => {
    const { anchored } = anchorNotes(lines, [
      note({ message: 'Remove it.', path: 'cmd/plan.go', start_line: 12 }),
    ])
    expect([...anchored.keys()]).toEqual([0])
  })

  it('keeps a note without a place above the log', () => {
    const { loose } = anchorNotes(lines, [note({ message: 'The cache was full.' })])
    expect(loose).toHaveLength(1)
  })
})

describe('buildRows', () => {
  const parsed = parseLog('one\ntwo\n')

  it('has the head and nothing else for a step that is closed', () => {
    const { rows } = buildRows({ parsed, isOpen: () => false, heads: true, anchored: new Map(), loose: [] })
    expect(rows.map((r) => r.kind)).toEqual(['head'])
  })

  it('shows the lines of one step alone without a head', () => {
    const { rows } = buildRows({ parsed, isOpen: () => false, heads: false, anchored: new Map(), loose: [] })
    expect(rows.map((r) => r.kind)).toEqual(['gap', 'line', 'line', 'gap'])
  })
})

describe('the place of a row', () => {
  const parsed = parseLog('short\nlong long long\nshort\n')
  const { rows } = buildRows({ parsed, isOpen: () => true, heads: true, anchored: new Map(), loose: [] })
  const metrics: Metrics = { cpl: 5, lineH: 20, headH: 32, wrap: true }
  const offsets = offsetsOf(rows, parsed.lines, metrics)

  it('counts the lines a long line turns into', () => {
    expect([...offsets]).toEqual([0, 32, 37, 57, 117, 137, 142])
  })

  it('is one line high when lines do not wrap', () => {
    expect([...offsetsOf(rows, parsed.lines, { ...metrics, wrap: false })]).toEqual([
      0, 32, 37, 57, 77, 97, 102,
    ])
  })

  it('is found again by its height', () => {
    expect(rowAt(offsets, 60)).toBe(3)
    expect(rowAt(offsets, 5000)).toBe(rows.length - 1)
  })
})

const line = (n: number, section: number): LogLine => ({
  n,
  text: `line ${n}`,
  level: 'plain',
  failing: false,
  section,
})

const twoSteps: ParsedLog = {
  lines: Array.from({ length: 200 }, (_, i) => line(i + 1, i < 100 ? 0 : 1)),
  sections: [
    { index: 0, title: 'build', from: 0, to: 100 },
    { index: 1, title: 'test', from: 100, to: 200 },
  ],
}

const FRAME = 300

const laidOut = (isOpen: (section: number) => boolean) => {
  const built = buildRows({ parsed: twoSteps, isOpen, heads: true, anchored: new Map(), loose: [] })
  const offsets = offsetsOf(built.rows, twoSteps.lines, { cpl: 80, lineH: 20, headH: 32, wrap: true })
  const place = (hold: Hold) => scrollFor(hold, built, offsets, twoSteps.lines, FRAME)
  return { built, offsets, place }
}

describe('what a reader sees first', () => {
  const { built, offsets } = laidOut(() => true)

  it('is the head of a step or a line, with how far it stands from the top of the frame', () => {
    expect(seenAt(built, offsets, 0)).toEqual({ section: 0, y: 0 })
    expect(seenAt(built, offsets, 70)).toEqual({ line: 1, y: -13 })
  })

  it('is what follows the empty band between two rows', () => {
    expect(seenAt(built, offsets, 33)).toEqual({ line: 0, y: 4 })
  })
})

describe('where a log is scrolled to', () => {
  const both = laidOut(() => true)

  it('shows a line that is asked for a third of the way down', () => {
    expect(both.place({ line: 50 })).toBe(37 + 50 * 20 - FRAME / 3)
  })

  it('stays within what can be scrolled', () => {
    expect(both.place({ line: 1 })).toBe(0)
    expect(both.place({ line: 199 })).toBe(2 * (32 + 10 + 2000) - FRAME)
  })

  it('keeps the row that is seen first where it is when another step opens or closes', () => {
    const before = 2042 + 37 + 40 * 20
    const seen = seenAt(both.built, both.offsets, before + 7)
    expect(both.place(seen ?? {})).toBe(before + 7)
    expect(laidOut((s) => s === 1).place(seen ?? {})).toBe(before + 7 - 2010)
  })

  it('shows the head of a step whose lines were closed', () => {
    expect(laidOut((s) => s === 0).place({ line: 150, y: -5 })).toBe(2042 + 32 - FRAME)
    expect(laidOut((s) => s === 1).place({ line: 50, y: -5 })).toBe(0)
  })

  it('has no place for a line that is not there', () => {
    expect(both.place({ line: 900 })).toBeNull()
  })
})

describe('the marks beside the scroll bar', () => {
  it('stand where the lines are, or at the head of a step that is closed, each place once', () => {
    const { built, offsets } = laidOut((s) => s === 0)
    expect(marksOf([0, 1, 50, 150, 160], built, offsets, twoSteps.lines)).toEqual([2, 2.5, 50, 98.5])
    expect(marksOf([], built, offsets, twoSteps.lines)).toEqual([])
  })
})

describe('searchLines', () => {
  const { lines } = parseLog('PASS a\nfail b\npass c\n')

  it('ignores case and waits for two letters', () => {
    expect(searchLines(lines, 'pass')).toEqual([0, 2])
    expect(searchLines(lines, 'p')).toEqual([])
  })

  it('reads the log once for the same words', () => {
    expect(searchLines(lines, 'pass')).toBe(searchLines(lines, ' PASS '))
    expect(searchLines(lines, 'fail')).toEqual([1])
  })
})

describe('nextIn', () => {
  it('goes to the next entry and starts again after the last one', () => {
    expect(nextIn([2, 5, 9], 5, 1)).toBe(9)
    expect(nextIn([2, 5, 9], 9, 1)).toBe(2)
  })

  it('goes back and starts again at the end', () => {
    expect(nextIn([2, 5, 9], 5, -1)).toBe(2)
    expect(nextIn([2, 5, 9], 2, -1)).toBe(9)
    expect(nextIn([], 2, -1)).toBe(-1)
  })
})
