import { describe, expect, it } from 'vite-plus/test'
import { STACKS, noteOf, stackOf } from './stacks'

describe('STACKS', () => {
  it('has a unique id and a command for every stack', () => {
    expect(new Set(STACKS.map((s) => s.id)).size).toBe(STACKS.length)
    for (const s of STACKS) {
      expect(s.record).not.toBe('')
      expect(s.run).not.toBe('')
    }
  })

  it('names the native command of each stack', () => {
    expect(stackOf('go').record).toContain('go test -json')
    expect(stackOf('dotnet').record).toContain('dotnet test --logger')
    expect(stackOf('jest').record).toContain('--json')
    expect(stackOf('vitest').record).toContain('--reporter=json')
    expect(stackOf('node').record).toContain('--test-reporter=tap')
    expect(stackOf('pytest').record).toContain('--junitxml')
    expect(stackOf('libtest').record).toContain('--format json')
    expect(stackOf('phpunit').record).toContain('--log-junit')
    expect(stackOf('swift').record).toContain('--xunit-output')
  })

  it('names the one file of a stack where its command writes it', () => {
    for (const { id, file, record } of STACKS.filter((s) => s.file))
      expect(`${record} ${noteOf(id)}`).toContain(file)
    expect(STACKS.filter((s) => !s.file).map((s) => s.id)).toEqual(['maven', 'gradle'])
  })

  it('falls back to the first stack for an unknown id', () => {
    expect(stackOf('cobol').id).toBe('go')
  })

  it('has no note for a stack that needs none', () => {
    expect(noteOf('go')).toBe('')
    expect(noteOf('libtest')).toContain('nightly')
  })
})
