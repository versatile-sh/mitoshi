import { describe, expect, it } from 'vite-plus/test'
import { createModality } from './useInputModality'

const press = { metaKey: false, ctrlKey: false, altKey: false }

describe('createModality', () => {
  it('starts without a ring', () => {
    expect(createModality().rings()).toBe(false)
  })

  it('rings after a plain key press', () => {
    const modality = createModality()
    modality.key(press)
    expect(modality.rings()).toBe(true)
  })

  it('ignores a key press with a modifier', () => {
    const modality = createModality()
    modality.key({ ...press, metaKey: true })
    modality.key({ ...press, ctrlKey: true })
    modality.key({ ...press, altKey: true })
    expect(modality.rings()).toBe(false)
  })

  it('stops ringing at the next pointer press', () => {
    const modality = createModality()
    modality.key(press)
    modality.pointer()
    expect(modality.rings()).toBe(false)
  })
})
