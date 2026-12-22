import { describe, expect, it } from 'vite-plus/test'
import {
  changedOwners,
  countLabel,
  everyOwner,
  isTicked,
  needsChoice,
  readOrgsDoc,
  toggled,
} from './orgsModel'

const body = {
  owners: [
    { login: 'acme', repos: 12 },
    { login: 'ana', repos: 1 },
  ],
  partial: false,
  selected: [],
  chosen: false,
  version: 0,
  persisted: true,
  pinned: false,
}

describe('readOrgsDoc', () => {
  it('reads the owners and the scope', () => {
    expect(readOrgsDoc({ ...body, pinned: true, pinned_reason: 'the --org flag' })).toMatchObject({
      owners: [
        { login: 'acme', repos: 12 },
        { login: 'ana', repos: 1 },
      ],
      pinned: true,
      pinnedReason: 'the --org flag',
      chosen: false,
    })
  })

  it('is null for an empty body', () => {
    expect(readOrgsDoc({})).toBeNull()
    expect(readOrgsDoc(null)).toBeNull()
  })
})

describe('the choice', () => {
  it('ticks and unticks case-insensitively, keeping the list sorted', () => {
    expect(toggled([], 'Ana', true)).toEqual(['ana'])
    expect(toggled(['ana'], 'acme', true)).toEqual(['acme', 'ana'])
    expect(toggled(['acme', 'ana'], 'ACME', false)).toEqual(['ana'])
    expect(toggled(['ana'], 'ana', false)).toEqual([])
  })

  it('knows what is ticked and names every owner when show-all goes off', () => {
    expect(isTicked(['acme'], 'Acme')).toBe(true)
    expect(isTicked([], 'acme')).toBe(false)
    expect(everyOwner(readOrgsDoc(body)?.owners ?? [])).toEqual(['acme', 'ana'])
  })

  it('marks a partial count with a plus sign', () => {
    expect(countLabel(3, false)).toBe('3')
    expect(countLabel(3, true)).toBe('3+')
  })
})

describe('changedOwners', () => {
  it.each([
    ['nothing', ['acme'], ['Acme'], 0],
    ['one more and one less', ['acme'], ['ana'], 2],
    ['every organization to some', [], ['acme', 'ana'], 1],
    ['some to every organization', ['acme'], [], 1],
    ['every organization, still', [], [], 0],
  ])('counts what a choice changes: %s', (_name, saved, next, want) => {
    expect(changedOwners(saved, next)).toBe(want)
  })
})

describe('needsChoice', () => {
  it('asks once, when several owners are visible, nothing was chosen and nothing is fixed', () => {
    expect(needsChoice(readOrgsDoc(body))).toBe(true)
  })

  it.each([
    ['a single owner', { ...body, owners: [{ login: 'acme', repos: 1 }] }],
    ['a saved choice', { ...body, chosen: true, version: 1 }],
    ['a pinned scope', { ...body, pinned: true }],
  ])('stays quiet for %s', (_name, doc) => {
    expect(needsChoice(readOrgsDoc(doc))).toBe(false)
  })

  it('stays quiet without a document', () => {
    expect(needsChoice(null)).toBe(false)
    expect(needsChoice(undefined)).toBe(false)
  })
})
