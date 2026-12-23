import { describe, expect, it } from 'vite-plus/test'
import { createModality } from './useInputModality'

const press = (key: string, held: Partial<Record<'metaKey' | 'ctrlKey' | 'altKey', boolean>> = {}) => ({
  key,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  ...held,
})

const after = (...keys: string[]): boolean => {
  const modality = createModality()
  for (const key of keys) modality.key(press(key))
  return modality.rings()
}

describe('createModality', () => {
  it('starts without a ring', () => {
    expect(createModality().rings()).toBe(false)
  })

  describe('when a key moves the focus', () => {
    it.each(['Tab', 'ArrowDown', 'ArrowLeft', 'Home', 'End', 'PageUp'])('rings after %s', (key) => {
      expect(after(key)).toBe(true)
    })

    it('keeps the ring while the keyboard acts on what it reached', () => {
      expect(after('Tab', 'Enter', 'Escape', ' ')).toBe(true)
    })
  })

  describe('when a key does not move the focus', () => {
    it.each(['PrintScreen', 'Meta', 'Shift', 'AltGraph', 'CapsLock', 'k', '[', 'Enter', 'Escape', ' ', 'F5'])(
      'stays without a ring after %s',
      (key) => {
        expect(after(key)).toBe(false)
      },
    )

    it('stays without a ring after a shortcut or a window switch', () => {
      const modality = createModality()
      modality.key(press('Tab', { metaKey: true }))
      modality.key(press('Tab', { altKey: true }))
      modality.key(press('Tab', { ctrlKey: true }))
      expect(modality.rings()).toBe(false)
    })

    it('stays without a ring when an arrow moves the caret of a text field', () => {
      const modality = createModality()
      modality.key(press('ArrowDown'), true)
      expect(modality.rings()).toBe(false)
    })
  })

  it('leaves a text field with a ring on the next control', () => {
    const modality = createModality()
    modality.key(press('Tab'), true)
    expect(modality.rings()).toBe(true)
  })

  it('stops ringing at the next pointer press', () => {
    const modality = createModality()
    modality.key(press('Tab'))
    modality.pointer()
    expect(modality.rings()).toBe(false)
  })
})
