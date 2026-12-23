import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { lastPipelineView, rememberPipelineView } from './lastView'

const kept = new Map<string, string>()

beforeEach(() => {
  kept.clear()
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => kept.get(key) ?? null,
    setItem: (key: string, value: string) => kept.set(key, value),
  })
})

afterEach(() => vi.unstubAllGlobals())

describe('the view in which the jobs of a run open', () => {
  it('is the canvas until the reader chooses', () => {
    expect(lastPipelineView()).toBe('canvas')
  })

  it('is the one they looked at last', () => {
    rememberPipelineView('graph')
    expect(lastPipelineView()).toBe('graph')
    rememberPipelineView('canvas')
    expect(lastPipelineView()).toBe('canvas')
  })

  it('is the canvas when the browser holds a view that no longer exists', () => {
    rememberPipelineView('graph')
    for (const key of kept.keys()) kept.set(key, 'list')
    expect(lastPipelineView()).toBe('canvas')
  })
})
