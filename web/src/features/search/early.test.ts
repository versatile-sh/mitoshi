import { describe, expect, it } from 'vite-plus/test'
import { withKey, withPaste } from './early'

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
      return next !== null && typeof next === 'object' ? next.text : text
    }, '')
    expect(typed).toBe('run 7')
  })

  it('chooses with Enter and closes with Escape', () => {
    expect(withKey('run', key('Enter'))).toBe('choose')
    expect(withKey('run', key('Escape'))).toBe('close')
  })

  it('keeps the keys that would move something on the page behind', () => {
    for (const name of ['Tab', 'ArrowDown', 'ArrowUp', 'Home', 'End', 'PageDown'])
      expect(withKey('run', key(name))).toBe('nothing')
  })

  it('takes no key that does nothing here', () => {
    for (const name of ['Shift', 'F5', 'Dead', 'AudioVolumeUp'])
      expect(withKey('run', key(name))).toBeNull()
  })

  it('leaves a shortcut and an unfinished letter to the browser', () => {
    expect(withKey('run', key('k', { ctrlKey: true }))).toBeNull()
    expect(withKey('run', key('k', { metaKey: true }))).toBeNull()
    expect(withKey('run', key('s', { altKey: true }))).toBeNull()
    expect(withKey('run', key('a', { isComposing: true }))).toBeNull()
  })

  it('takes a paste as one line', () => {
    expect(withPaste('', 'https://github.com/acme/web/pull/7\n')).toBe('https://github.com/acme/web/pull/7')
    expect(withPaste('fix ', 'the\r\ncache')).toBe('fix thecache')
  })
})
