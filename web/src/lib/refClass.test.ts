import { describe, expect, it } from 'vite-plus/test'
import { classify, isRefClass, refClassOf } from './refClass'

describe('classify', () => {
  it('calls pull request and merge queue events pr whatever the branch', () => {
    expect(classify('pull_request', 'main', 'main')).toBe('pr')
    expect(classify('pull_request_target', 'feature/x', 'main')).toBe('pr')
    expect(classify('merge_group', 'gh-readonly-queue/main/pr-4-abc', 'main')).toBe('pr')
  })
  it('calls scheduled runs default', () => {
    expect(classify('schedule', '', '')).toBe('default')
  })
  it('compares the branch with the known default branch', () => {
    expect(classify('push', 'develop', 'develop')).toBe('default')
    expect(classify('push', 'main', 'develop')).toBe('other')
    expect(classify('push', 'feature/x', 'develop')).toBe('other')
  })
  it('assumes main, master and trunk while the default branch is unknown', () => {
    expect(classify('push', 'main')).toBe('default')
    expect(classify('push', 'Master')).toBe('default')
    expect(classify('push', 'trunk')).toBe('default')
    expect(classify('push', 'release/1')).toBe('other')
    expect(classify('push', '')).toBe('other')
  })
})

describe('refClassOf', () => {
  it('prefers the class the server stamped', () => {
    expect(refClassOf({ ref_class: 'other', event: 'push', branch: 'main' })).toBe('other')
  })
  it('derives the class for a row without one', () => {
    expect(refClassOf({ event: 'push', branch: 'main' })).toBe('default')
    expect(refClassOf({ event: 'pull_request', branch: 'main' })).toBe('pr')
    expect(refClassOf({})).toBe('other')
  })
  it('ignores a class it does not know', () => {
    expect(refClassOf(JSON.parse('{"ref_class":"bogus","event":"push","branch":"main"}'))).toBe('default')
  })
})

describe('isRefClass', () => {
  it('accepts the three classes only', () => {
    expect(['default', 'pr', 'other'].every(isRefClass)).toBe(true)
    expect(isRefClass('main')).toBe(false)
  })
})
