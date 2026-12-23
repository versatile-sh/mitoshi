import { describe, expect, it } from 'vite-plus/test'
import { job } from '../run/testViews'
import { boundLog, isSilentJob, isSilentStep, neverRan } from './api'

describe('boundLog', () => {
  it('leaves a small log untouched', () => {
    expect(boundLog('a\nb', 0, 100)).toEqual({ text: 'a\nb', skipped: 0 })
  })

  it('keeps the end from the start of a line and counts what it leaves out', () => {
    expect(boundLog('one\ntwo\nthree\nfour', 0, 10)).toEqual({ text: 'four', skipped: 3 })
  })

  it('counts on from the lines the server left out', () => {
    expect(boundLog('one\ntwo\nthree\nfour', 40, 10).skipped).toBe(43)
  })
})

describe('neverRan', () => {
  it('is true for a skipped job and for one that ended before it started', () => {
    expect(neverRan(job({ conclusion: 'skipped' }))).toBe(true)
    expect(neverRan(job({ conclusion: 'cancelled' }))).toBe(true)
  })

  it('is false for a job that ran or still waits', () => {
    expect(neverRan(job({ conclusion: 'success', started_at: '2026-12-22T19:49:44Z' }))).toBe(false)
    expect(neverRan(job({ status: 'queued' }))).toBe(false)
  })
})

describe('isSilentJob', () => {
  it('is true for a job that was skipped, never ran or waits for a runner', () => {
    expect(isSilentJob(job({ conclusion: 'skipped', started_at: '2026-12-22T19:49:44Z' }))).toBe(true)
    expect(isSilentJob(job({ conclusion: 'cancelled' }))).toBe(true)
    expect(isSilentJob(job({ status: 'queued' }))).toBe(true)
  })

  it('is false once a runner has started it', () => {
    expect(isSilentJob(job({ status: 'in_progress', started_at: '2026-12-22T19:49:44Z' }))).toBe(false)
  })
})

describe('isSilentStep', () => {
  it('is true for a step that was skipped or has not begun', () => {
    expect(isSilentStep({ status: 'completed', conclusion: 'skipped' })).toBe(true)
    expect(isSilentStep({ status: 'queued', conclusion: '' })).toBe(true)
    expect(isSilentStep({ status: 'pending', conclusion: '' })).toBe(true)
  })

  it('is false for one that runs or ran', () => {
    expect(isSilentStep({ status: 'in_progress', conclusion: '' })).toBe(false)
    expect(isSilentStep({ status: 'completed', conclusion: 'failure' })).toBe(false)
  })
})
