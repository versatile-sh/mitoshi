import { describe, expect, it } from 'vite-plus/test'
import {
  commonLead,
  fullReportFor,
  listText,
  reportName,
  sentences,
  stackName,
  stackOf,
  unitHead,
  unitOf,
  unitsText,
} from './stacks'

describe('a stack', () => {
  it('has its own words for what holds its tests', () => {
    expect(stackOf('go')).toMatchObject({ name: 'Go', unit: 'package', units: 'packages', browser: false })
    expect(stackOf('dotnet').units).toBe('classes')
    expect(unitHead(['playwright'])).toBe('Spec')
    expect(stackOf('playwright').browser).toBe(true)
  })

  it('keeps its id as its name when the page does not know it', () => {
    expect(stackOf('zig')).toEqual({ name: 'zig', unit: 'file', units: 'files', browser: false })
    expect(stackName('constructor')).toBe('constructor')
    expect(stackName('')).toBe('Unknown tool')
  })
})

describe('several stacks together', () => {
  it('share a word only when all of them have it', () => {
    expect(unitOf(['pytest', 'vitest']).units).toBe('files')
    expect(unitOf(['playwright', 'go']).units).toBe('groups')
    expect(unitOf([]).units).toBe('groups')
    expect(unitsText(['playwright', 'go', 'pytest', 'vitest'])).toBe('specs, packages and files')
  })

  it('are listed the way a sentence does', () => {
    expect(listText([])).toBe('')
    expect(listText(['Go'])).toBe('Go')
    expect(listText(['a', 'b', 'c'], 'or')).toBe('a, b or c')
  })
})

describe('what a report lacks', () => {
  it('comes with the way to a fuller report where the tool has one', () => {
    expect(fullReportFor({ framework: 'playwright', limited: true })).toMatch(/JUnit file.*blob report/)
    expect(fullReportFor({ framework: 'cypress', limited: false })).toMatch(
      /Cypress did not.*cypress\.config\.js/,
    )
    expect(fullReportFor({ framework: 'go', limited: true })).toMatch(/report of Go.*go test -json/)
  })

  it('is told alone where no format of the tool has more', () => {
    expect(fullReportFor({ framework: 'pytest', limited: true })).toBe(
      'The report of pytest does not carry this.',
    )
    expect(reportName({ framework: 'rspec', limited: true })).toBe('The report of RSpec')
    expect(sentences('One.', '', 'Two.')).toBe('One. Two.')
  })
})

describe('commonLead', () => {
  it('is the start that the packages, classes or files of a tool share', () => {
    expect(commonLead('go', ['ex.com/a/net', 'ex.com/a/net/http', 'ex.com/a/plan'])).toBe('ex.com/a/')
    expect(commonLead('java', ['com.acme.A', 'com.acme.web.B'])).toBe('com.acme.')
    expect(commonLead('phpunit', ['App\\Tests\\A', 'App\\Tests\\B'])).toBe('App\\Tests\\')
    expect(commonLead('rust', ['core::net', 'core::plan'])).toBe('core::')
    expect(commonLead('vitest', ['web/a.test.ts', 'web/lib/b.test.ts'])).toBe('web/')
  })

  it('leaves the last name of the only path and takes nothing from paths that differ at once', () => {
    expect(commonLead('go', ['ex.com/a/net'])).toBe('ex.com/a/')
    expect(commonLead('go', ['one/a', 'two/a'])).toBe('')
    expect(commonLead('go', [])).toBe('')
    expect(commonLead('tap', ['a/b', 'a/c'])).toBe('')
  })
})
