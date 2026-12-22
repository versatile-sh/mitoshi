import { describe, expect, it } from 'vite-plus/test'
import { job } from '../run/testViews'
import { boundLog, neverRan } from './api'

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
