import { describe, expect, it } from 'vite-plus/test'
import { countPlaces, fileInRepo, groupPlaces, placeAt, placesOf, ruleName } from './places'
import { readFailures } from './report'

const found = (rule: string, file: string, message: string, ...lines: number[]) => {
  const [cause] = readFailures({ causes: [{ kind: 'lint', repo: 'o/shop', rule, file, message }] }).causes
  if (!cause) throw new Error('no cause')
  return { cause, lines }
}

const comments = placesOf([
  found('doc-comment', 'jobs.go', 'doc-comment: doc comment on jobs', 41),
  found('doc-comment', 'jobs.go', 'doc-comment: doc comment on pages', 30),
  found('doc-comment', 'api.go', 'doc-comment: doc comment on runs', 12),
])

const clocks = placesOf([
  found('clock-seam', 'follow.go', 'clock-seam: time.Now: use the clock', 88, 12),
  found('clock-seam', 'engine.go', 'clock-seam: time.Now: use the clock', 33),
])

describe('fileInRepo', () => {
  it('leaves out the folder a runner checks the code out to', () => {
    expect(fileInRepo('/home/runner/work/shop/shop/src/total.ts')).toBe('src/total.ts')
    expect(fileInRepo('D:\\a\\shop\\shop\\src\\total.ts')).toBe('src\\total.ts')
    expect(fileInRepo('/__w/shop/shop/src/total.ts')).toBe('src/total.ts')
  })

  it('leaves every other path alone', () => {
    expect(fileInRepo('src/total.ts')).toBe('src/total.ts')
    expect(fileInRepo('/usr/lib/go/src/testing/testing.go')).toBe('/usr/lib/go/src/testing/testing.go')
  })
})

describe('the places of a rule', () => {
  it('stand by file and line, without the name of the rule in what was said', () => {
    expect(comments.map((p) => [placeAt(p), p.said])).toEqual([
      ['api.go:12', 'doc comment on runs'],
      ['jobs.go:30', 'doc comment on pages'],
      ['jobs.go:41', 'doc comment on jobs'],
    ])
  })

  it('are one for each line, also where the same is said twice in a file', () => {
    expect(clocks.map(placeAt)).toEqual(['engine.go:33', 'follow.go:12, 88'])
    expect(countPlaces(clocks)).toBe(3)
  })

  it('have the lines of the newest run that found them', () => {
    const older = found('clock-seam', 'engine.go', 'time.Now: use the clock', 30)
    expect(placesOf([found('clock-seam', 'engine.go', 'time.Now: use the clock', 33), older])).toHaveLength(1)
    expect(
      placesOf([found('clock-seam', 'engine.go', 'time.Now: use the clock', 33), older])[0]?.lines,
    ).toEqual([33])
  })

  it('count once where nobody named a line', () => {
    expect(countPlaces(placesOf([found('unused', 'a.go', 'x is unused')]))).toBe(1)
  })
})

describe('the name of a rule', () => {
  it('says how many places broke it and in how many files', () => {
    expect(ruleName('doc-comment', comments)).toBe('doc-comment, 3 places in 2 files')
  })

  it('adds what it says when that is the same of all', () => {
    expect(ruleName('clock-seam', clocks)).toBe('clock-seam, 3 places in 2 files: time.Now: use the clock')
  })

  it('leaves out the files when the log named none', () => {
    const places = placesOf([found('unused', '', 'a is unused'), found('unused', '', 'b is unused')])
    expect(ruleName('unused', places)).toBe('unused, 2 places')
  })
})

describe('the list of places', () => {
  it('names each file once, with its lines and what was said there', () => {
    expect(groupPlaces(comments)).toEqual([
      { head: 'api.go', rows: [{ at: '12', said: 'doc comment on runs' }] },
      {
        head: 'jobs.go',
        rows: [
          { at: '30', said: 'doc comment on pages' },
          { at: '41', said: 'doc comment on jobs' },
        ],
      },
    ])
  })

  it('writes what is the same of all places once', () => {
    expect(groupPlaces(clocks)).toEqual([
      {
        head: 'time.Now: use the clock',
        rows: [
          { at: 'engine.go:33', said: '' },
          { at: 'follow.go:12, 88', said: '' },
        ],
      },
    ])
  })
})
