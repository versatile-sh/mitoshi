import { afterEach, beforeEach, describe, expect, it } from 'vite-plus/test'
import { atEdge, MAX_PANES, panesOf, type Node, type Pane } from '../../lib/board'
import { draftNow, redraft, replaceDraft, showGallery, startEditing, stopEditing, undoDraft } from './session'

const pane = (id: string): Pane => ({ id, panel: 'cost', size: 1 })
const two = atEdge(pane('a'), 'right', pane('b'))
const ids = (): string[] => panesOf(draftNow()?.root ?? null).map((p) => p.id)

beforeEach(() => startEditing(two))
afterEach(() => stopEditing())

describe('a board that is edited', () => {
  it('changes and says what became of it', () => {
    redraft(
      (root) => atEdge(root, 'left', pane('c')),
      (after, before) => `${panesOf(before).length} then ${panesOf(after).length}`,
    )
    expect(ids()).toEqual(['c', 'a', 'b'])
    expect(draftNow()?.said).toBe('2 then 3')
  })

  it('goes back one change at a time, and no further than how it began', () => {
    redraft((root) => atEdge(root, 'left', pane('c')))
    redraft((root) => atEdge(root, 'left', pane('d')))
    undoDraft()
    expect(ids()).toEqual(['c', 'a', 'b'])
    undoDraft()
    undoDraft()
    expect(draftNow()?.root).toBe(two)
  })

  it('keeps no step for a change that changed nothing', () => {
    redraft((root) => root)
    expect(draftNow()?.past).toEqual([])
  })

  it('may lose its last panel and gets a new one after that', () => {
    redraft(() => null)
    expect(draftNow()?.root).toBeNull()
    replaceDraft(() => pane('z'))
    expect(ids()).toEqual(['z'])
    undoDraft()
    expect(draftNow()?.root).toBeNull()
  })

  it('refuses one panel too many and says so', () => {
    let full: Node = pane('p0')
    for (let i = 1; i < MAX_PANES; i += 1) full = atEdge(full, i % 2 ? 'right' : 'bottom', pane(`p${i}`))
    startEditing(two)
    replaceDraft(() => atEdge(full, 'left', pane('one-more')))
    expect(draftNow()?.root).toBe(two)
    expect(draftNow()?.said).not.toBe('')
  })

  it('remembers whether its gallery is open', () => {
    showGallery(true)
    expect(draftNow()?.isAdding).toBe(true)
  })

  it('is gone when the editing stops', () => {
    stopEditing()
    expect(draftNow()).toBeNull()
    undoDraft()
    expect(draftNow()).toBeNull()
  })
})
