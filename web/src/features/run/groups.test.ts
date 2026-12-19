import { describe, expect, it } from 'vite-plus/test'
import { flipGroup, groupOpen, groupsHash, groupsOf } from './groups'
import { job } from './testViews'

const lane = (jobs = [job({ id: 1 }), job({ id: 2 })]) => ({ key: 'race', label: 'race', jobs })

describe('groups in the address', () => {
  it('reads and rewrites the groups without touching the selection', () => {
    const hash = '#/run/o/r/12/1?tab=jobs&job=3&open=a'
    expect(groupsOf(hash)).toEqual({ open: ['a'], shut: [] })
    expect(groupsHash(hash, { open: ['a', 'b'], shut: ['c'] })).toBe(
      '#/run/o/r/12/1?tab=jobs&job=3&open=a&open=b&shut=c',
    )
    expect(groupsHash(hash, { open: [], shut: [] })).toBe('#/run/o/r/12/1?tab=jobs&job=3')
  })

  it('keeps the pipeline tab and its selected job', () => {
    const hash = '#/run/o/r/12/1?tab=pipeline&job=5'
    expect(groupsHash(hash, { open: ['x'], shut: [] })).toBe('#/run/o/r/12/1?tab=pipeline&job=5&open=x')
  })

  it('reads no groups from another page', () => {
    expect(groupsOf('#/r/o/r/prs')).toEqual({ open: [], shut: [] })
  })

  it('leaves a hash that is not a run untouched', () => {
    expect(groupsHash('#/r/o/r/prs', { open: ['a'], shut: [] })).toBe('#/r/o/r/prs')
  })
})

describe('groupOpen', () => {
  const none = { open: [], shut: [] }

  it('stays closed by default', () => {
    expect(groupOpen(none, lane(), null)).toBe(false)
  })

  it('opens for the selected job and for a failed job', () => {
    expect(groupOpen(none, lane(), 2)).toBe(true)
    expect(groupOpen(none, lane([job({ id: 1, conclusion: 'failure' }), job({ id: 2 })]), null)).toBe(true)
  })

  it('lets the address force a group open or shut', () => {
    expect(groupOpen({ open: ['race'], shut: [] }, lane(), null)).toBe(true)
    expect(groupOpen({ open: [], shut: ['race'] }, lane(), 2)).toBe(false)
  })
})

describe('flipGroup', () => {
  it('shuts an open group and forgets the earlier override', () => {
    expect(flipGroup({ open: ['race'], shut: [] }, 'race', true)).toEqual({ open: [], shut: ['race'] })
  })

  it('opens a closed group', () => {
    expect(flipGroup({ open: [], shut: ['race'] }, 'race', false)).toEqual({ open: ['race'], shut: [] })
  })

  it('leaves the other groups alone', () => {
    expect(flipGroup({ open: ['a'], shut: ['b'] }, 'c', false)).toEqual({ open: ['a', 'c'], shut: ['b'] })
  })
})
