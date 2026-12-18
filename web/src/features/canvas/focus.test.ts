import { describe, expect, it } from 'vite-plus/test'
import { focusHash, focusOf, groupsHash, groupsOf } from './focus'

describe('focusOf', () => {
  it('reads the selected job and step from a run address', () => {
    expect(focusOf('#/run/o/r/12/1?tab=pipeline&job=5&step=2')).toEqual({ job: 5, step: 2 })
  })

  it('reads a job with no step', () => {
    expect(focusOf('#/run/o/r/12/1?tab=pipeline&job=5')).toEqual({ job: 5 })
  })

  it('reads nothing from a run address with no selection', () => {
    expect(focusOf('#/run/o/r/12/1?tab=pipeline')).toEqual({})
  })

  it('reads nothing from another page', () => {
    expect(focusOf('#/r/o/r/pipelines')).toEqual({})
  })
})

describe('focusHash', () => {
  it('puts the selection on the canvas tab of the same run and attempt', () => {
    expect(focusHash('#/run/o/r/12/2', { job: 5, step: 3 })).toBe('#/run/o/r/12/2?tab=pipeline&job=5&step=3')
  })

  it('leaves the other tab and pane behind', () => {
    const next = focusHash('#/run/o/r/12/1?tab=jobs&job=3&pane=logs', { job: 5 })
    expect(next).toBe('#/run/o/r/12/1?tab=pipeline&job=5')
  })

  it('clears the selection when the focus is empty', () => {
    expect(focusHash('#/run/o/r/12/1?tab=pipeline&job=5&step=2', {})).toBe('#/run/o/r/12/1?tab=pipeline')
  })

  it('leaves a hash that is not a run untouched', () => {
    expect(focusHash('#/r/o/r/pipelines', { job: 1 })).toBe('#/r/o/r/pipelines')
  })
})

describe('node and groups in the address', () => {
  it('reads a node that has no job', () => {
    expect(focusOf('#/run/o/r/12/1?tab=pipeline&node=grp%3Atest')).toEqual({ node: 'grp:test' })
  })

  it('writes a node selection and keeps the open groups', () => {
    expect(focusHash('#/run/o/r/12/1?open=a&shut=b', { node: 'grp:test' })).toBe(
      '#/run/o/r/12/1?tab=pipeline&node=grp%3Atest&open=a&shut=b',
    )
  })

  it('reads and rewrites the groups without touching the selection', () => {
    const hash = '#/run/o/r/12/1?tab=jobs&job=3&open=a'
    expect(groupsOf(hash)).toEqual({ open: ['a'], shut: [] })
    expect(groupsHash(hash, { open: ['a', 'b'], shut: ['c'] })).toBe(
      '#/run/o/r/12/1?tab=jobs&job=3&open=a&open=b&shut=c',
    )
    expect(groupsHash(hash, { open: [], shut: [] })).toBe('#/run/o/r/12/1?tab=jobs&job=3')
  })

  it('reads no groups from another page', () => {
    expect(groupsOf('#/r/o/r/prs')).toEqual({ open: [], shut: [] })
  })
})
