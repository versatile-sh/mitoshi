import { describe, expect, it } from 'vite-plus/test'
import { causeParts } from './causeText'

describe('causeParts', () => {
  it('leaves out the words that start every error and keeps what it was about beside the name', () => {
    expect(
      causeParts(
        'Error: expect(locator).toHaveText(expected) failed\nLocator: getByRole(\'status\')\nExpected: "Paid"',
      ),
    ).toEqual({
      name: 'expect(locator).toHaveText(expected) failed',
      about: 'Locator: getByRole(\'status\') · Expected: "Paid"',
    })
    expect(causeParts('TimeoutError: locator.click: Timeout <duration> exceeded.').name).toBe(
      'locator.click: Timeout <duration> exceeded.',
    )
    expect(
      causeParts('AssertionError: Timed out retrying after <duration>: expected 1 to equal 2').name,
    ).toBe('expected 1 to equal 2')
  })

  it('keeps a text that has nothing else, and any other kind of error whole', () => {
    expect(causeParts('Error:')).toEqual({ name: 'Error:', about: '' })
    expect(causeParts('TypeError: x is not a function').name).toBe('TypeError: x is not a function')
    expect(causeParts('')).toEqual({ name: '', about: '' })
  })
})
