import { describe, expect, it } from 'vite-plus/test'
import { errorParts } from './errorText'
import type { E2EError } from './types'

const error = (v: Partial<E2EError>): E2EError => ({
  message: '',
  stack: '',
  snippet: '',
  file: '',
  line: 0,
  ...v,
})

const runner = '    at runnable.fn (http://localhost:33059/__runner/runner.js:134514:19)'
const own = '    at Context.eval (webpack://shop/./cypress/e2e/cart.cy.js:4:39)'

describe('errorParts', () => {
  it('takes the calls a message ends with out of it', () => {
    const parts = errorParts(error({ message: `AssertionError: no total\n\nSecond line\n${own}\n${runner}` }))
    expect(parts.message).toBe('AssertionError: no total\n\nSecond line')
    expect(parts.stack).toBe(`${own}\n${runner}`)
  })

  it('drops the message that a stack repeats on top', () => {
    const parts = errorParts(
      error({
        message: 'Error: hidden\n\nLocator: x\n  - last seen\n',
        stack: `Error: hidden\n\nLocator: x\n${runner}`,
      }),
    )
    expect(parts.message).toBe('Error: hidden\n\nLocator: x\n  - last seen')
    expect(parts.stack).toBe(runner)
  })

  it('keeps a stack that starts with something else', () => {
    expect(errorParts(error({ message: 'no total', stack: `TypeError: no total\n${runner}` })).stack).toBe(
      `TypeError: no total\n${runner}`,
    )
  })

  it('has no stack when it only repeats the message', () => {
    expect(errorParts(error({ message: 'Error: x', stack: 'Error: x' })).stack).toBe('')
    expect(errorParts(error({ message: 'Error: x' })).stack).toBe('')
  })

  it('leaves a message alone when more text follows its calls', () => {
    const message = `Error: x\n${own}\nCaused by the hook`
    expect(errorParts(error({ message }))).toMatchObject({ message, stack: '' })
  })

  it('is thrown at the file the report names, else at the first call in the project', () => {
    const library = '    at check (webpack://shop/./node_modules/lib/index.js:1:2)'
    const message = `Error: x\n${runner}\n${library}\n${own}`
    expect(errorParts(error({ message, file: 'a.spec.ts', line: 7 })).place).toBe('a.spec.ts:7')
    expect(errorParts(error({ message })).place).toBe('cypress/e2e/cart.cy.js:4')
    expect(errorParts(error({ message: 'Error: x' })).place).toBe('')
  })
})
