import { describe, expect, it } from 'vite-plus/test'
import { withKey } from './early'

const key = (name: string, over: Partial<Parameters<typeof withKey>[1]> = {}) => ({
  key: name,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  isComposing: false,
  ...over,
})

describe('what is typed before the field is there', () => {
  it('is kept letter by letter, and a letter can be taken back', () => {
    const typed = ['r', 'u', 'x', 'Backspace', 'n', ' ', '7'].reduce((text, name) => {
      const next = withKey(text, key(name))
      return next ?? text
    }, '')
    expect(typed).toBe('run 7')
  })

  it('takes no key that writes nothing', () => {
    for (const name of ['Shift', 'Enter', 'ArrowDown', 'Escape', 'Tab', 'F5', 'Dead'])
      expect(withKey('run', key(name))).toBeNull()
  })

  it('leaves a shortcut and an unfinished letter to the browser', () => {
    expect(withKey('run', key('k', { ctrlKey: true }))).toBeNull()
    expect(withKey('run', key('k', { metaKey: true }))).toBeNull()
    expect(withKey('run', key('s', { altKey: true }))).toBeNull()
    expect(withKey('run', key('a', { isComposing: true }))).toBeNull()
  })
})
