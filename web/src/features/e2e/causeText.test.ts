import { describe, expect, it } from 'vite-plus/test'
import { causeParts, restOf } from './causeText'

describe('causeParts', () => {
  it('leaves out the words that start every error and keeps what it was about beside the name', () => {
    expect(
      causeParts(
        "Error: expect(locator).toBeVisible() failed\nLocator: getByRole('status')\nExpected: visible",
      ),
    ).toEqual({
      name: 'expect(locator).toBeVisible() failed',
      about: "Locator: getByRole('status') · Expected: visible",
    })
    expect(causeParts('TimeoutError: locator.click: Timeout <duration> exceeded.').name).toBe(
      'locator.click: Timeout <duration> exceeded.',
    )
    expect(
      causeParts('AssertionError: Timed out retrying after <duration>: expected 1 to equal 2').name,
    ).toBe('expected 1 to equal 2')
  })

  it('says first what the test expected and what came instead, where the tool tells both', () => {
    expect(
      causeParts(
        'Error: expect(locator).toHaveText(expected) failed\n\nLocator:  getByRole(\'heading\')\nExpected: "Order confirmed"\nReceived: "Card declined"\nTimeout:  5000ms',
      ),
    ).toEqual({
      name: 'Expected "Order confirmed", received "Card declined"',
      about:
        "expect(locator).toHaveText(expected) failed · Locator:  getByRole('heading') · Timeout:  5000ms",
    })
    expect(
      causeParts(
        'Error: expect(locator).toContainText(expected) failed\nExpected substring: "Paid"\nError: element(s) not found',
      ),
    ).toEqual({
      name: 'Expected "Paid", element(s) not found',
      about: 'expect(locator).toContainText(expected) failed',
    })
  })

  it('says the text the test waited for where nobody tells what came instead', () => {
    expect(
      causeParts(
        'Error: expect(locator).toHaveText(expected) failed\nLocator: getByRole(\'status\')\nExpected: "Paid"',
      ),
    ).toEqual({
      name: 'Expected "Paid"',
      about: "expect(locator).toHaveText(expected) failed · Locator: getByRole('status')",
    })
  })

  it('leaves a value that goes over several lines to the whole text', () => {
    const list = 'Error: expect(received).toEqual(expected)\nExpected: [\n  1\n]\nReceived: [\n  2\n]'
    expect(causeParts(list).name).toBe('expect(received).toEqual(expected)')
  })

  it('keeps a text that has nothing else, and any other kind of error whole', () => {
    expect(causeParts('Error:')).toEqual({ name: 'Error:', about: '' })
    expect(causeParts('TypeError: x is not a function').name).toBe('TypeError: x is not a function')
    expect(causeParts('')).toEqual({ name: '', about: '' })
  })
})

describe('restOf', () => {
  it('has the lines after the one that names the error, as they were written', () => {
    expect(restOf('Error: failed\n\n  - expected\n  + received\n')).toBe('  - expected\n  + received')
    expect(restOf('\nError: failed\nat a.ts:3')).toBe('at a.ts:3')
  })

  it('has nothing for an error of one line, or for none', () => {
    expect(restOf('Error: failed\n')).toBe('')
    expect(restOf('')).toBe('')
  })
})
