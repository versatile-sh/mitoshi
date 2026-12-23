import { afterEach, describe, expect, it } from 'vite-plus/test'
import { assistantIsOpen, closeAssistant, openAssistant } from './panel'

afterEach(closeAssistant)

describe('the panel of the assistant', () => {
  it('counts as open from the moment a person asks for it, so that the keys they type next move nothing', () => {
    expect(assistantIsOpen()).toBe(false)
    openAssistant()
    expect(assistantIsOpen()).toBe(true)
    closeAssistant()
    expect(assistantIsOpen()).toBe(false)
  })
})
