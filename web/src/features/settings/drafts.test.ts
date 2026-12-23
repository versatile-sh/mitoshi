import { describe, expect, it } from 'vite-plus/test'
import { draftStore, keyedDrafts, type DraftStore, type KeyedDrafts } from './drafts'

const valueOf = <T>(store: DraftStore<T>): T[] => {
  const seen: T[] = []
  store.edit((draft) => {
    seen.push(draft)
    return draft
  })
  return seen
}

const draftOf = (store: KeyedDrafts<string>, key: string): (string | undefined)[] => {
  const seen: (string | undefined)[] = []
  store.edit(key, (draft) => {
    seen.push(draft)
    return draft ?? ''
  })
  return seen
}

describe('draftStore', () => {
  it('drops what was sent once it is saved', () => {
    const store = draftStore({ fast: '' })
    store.edit(() => ({ fast: '5' }))
    store.send()()
    expect(valueOf(store)).toEqual([{ fast: '' }])
  })

  it('keeps what was typed while it was saved', () => {
    const store = draftStore({ fast: '' })
    store.edit(() => ({ fast: '5' }))
    const saved = store.send()
    store.edit(() => ({ fast: '56' }))
    saved()
    expect(valueOf(store)).toEqual([{ fast: '56' }])
  })
})

describe('keyedDrafts', () => {
  it('drops the one that was sent and leaves the others', () => {
    const store = keyedDrafts<string>()
    store.edit('a', () => 'one')
    store.edit('b', () => 'two')
    store.send('a')()
    expect(draftOf(store, 'a')).toEqual([undefined])
    expect(draftOf(store, 'b')).toEqual(['two'])
  })

  it('keeps what was typed while it was saved', () => {
    const store = keyedDrafts<string>()
    store.edit('a', () => 'one')
    const saved = store.send('a')
    store.edit('a', (was) => `${was} more`)
    saved()
    expect(draftOf(store, 'a')).toEqual(['one more'])
  })

  describe('when a new thing got its name with the save', () => {
    it('moves what was typed since to that name', () => {
      const store = keyedDrafts<string>()
      store.edit('', () => 'one')
      const saved = store.send('')
      store.edit('', (was) => `${was} more`)
      saved('RULE001')
      expect(draftOf(store, '')).toEqual([undefined])
      expect(draftOf(store, 'RULE001')).toEqual(['one more'])
    })

    it('leaves nothing under it when nothing was typed since', () => {
      const store = keyedDrafts<string>()
      store.edit('', () => 'one')
      store.send('')('RULE001')
      expect(draftOf(store, 'RULE001')).toEqual([undefined])
    })
  })
})
