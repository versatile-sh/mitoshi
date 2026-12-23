import { describe, expect, it } from 'vite-plus/test'
import { extension } from './testData'
import { addsText, deedText, didText, partAbout, partName, placeText, shortDigest } from './words'

describe('the words about an extension', () => {
  it('counts what it adds by kind', () => {
    expect(
      addsText(
        extension({
          adds: [
            { kind: 'link', id: 'a' },
            { kind: 'link', id: 'b' },
            { kind: 'test-reader', id: 'c' },
          ],
        }),
      ),
    ).toBe('1 test reader, 2 links')
  })

  it('says what it did, and that it did nothing', () => {
    expect(didText(extension({}))).toBe('Nothing yet')
    const did = { runs: 3, findings: 1, messages: 0, reports: 0, results: 0, errors: 2, ms: 9, recent: null }
    expect(didText(extension({ did }))).toBe('1 finding in 3 runs, 2 errors')
    expect(deedText({ at: '', kind: 'sink', part: 'a', count: 1, ms: 12 })).toBe('1 message in 12 ms')
    expect(deedText({ at: '', kind: 'sink', part: 'a', count: 0, ms: 12, error: 'answered 500' })).toBe(
      'answered 500',
    )
  })

  it('shortens a digest', () => {
    expect(shortDigest(`sha256:${'ab'.repeat(32)}`)).toBe('abababababab')
  })
})

describe('the parts of an extension', () => {
  it('go by their title, or by their name where the title says what they hear or read', () => {
    expect(partName({ kind: 'panel', id: 'slowest', title: 'Slowest workflows' })).toBe('Slowest workflows')
    expect(partName({ kind: 'detector', id: 'one-long-step' })).toBe('one-long-step')
    const sink = { kind: 'sink' as const, id: 'space', title: 'failure, regression' }
    expect([partName(sink), partAbout(sink)]).toEqual([
      'space',
      'sends when a run fails or a run gets slower',
    ])
    expect(partAbout({ kind: 'test-reader', id: 'output', title: 'output.xml' })).toBe('reads output.xml')
  })

  it('say where a mistake is', () => {
    expect(placeText({ file: 'extension.yaml', line: 6 })).toBe('extension.yaml:6')
    expect(placeText({})).toBe('')
  })
})
