import { describe, expect, it } from 'vite-plus/test'
import type { Node } from '../../lib/board'
import { placeToSend } from './copying'
import { asLinked, asShared, STANDARD } from './open'

const shown: Node = {
  dir: 'row',
  size: 1,
  parts: [
    { id: 'a', panel: 'cost', size: 0.5 },
    { id: 'b', panel: 'wait', repo: 'acme/web', size: 0.5 },
  ],
}
const LAYOUT = 'r2*500*cost*500*wait*_*acme*web'

describe('the link to a dashboard', () => {
  it('brings its layout and its name, for nobody else has it stored', () => {
    expect(placeToSend({ id: 'costs', name: 'Costs & waits', isShared: false, shown })).toBe(
      `/?tab=dashboard&layout=${LAYOUT}&title=Costs+%26+waits`,
    )
  })

  it('has no name for the default one, which is another one for its reader', () => {
    expect(placeToSend({ id: STANDARD, name: 'Dashboard', isShared: false, shown })).toBe(
      `/?tab=dashboard&layout=${LAYOUT}`,
    )
  })

  it('names one that everybody sees, so that its reader sees the changes as well', () => {
    expect(placeToSend({ id: asShared('team'), name: 'Team', isShared: true, shown })).toBe(
      '/?tab=dashboard&board=shared.team',
    )
  })

  it('is the same link again for one that came with a link', () => {
    const id = asLinked({ layout: LAYOUT, name: 'Costs' })
    expect(placeToSend({ id, name: 'Costs', isShared: false, shown })).toBe(
      `/?tab=dashboard&layout=${LAYOUT}&title=Costs`,
    )
    const untitled = asLinked({ layout: LAYOUT, name: '' })
    expect(placeToSend({ id: untitled, name: 'From a link', isShared: false, shown })).toBe(
      `/?tab=dashboard&layout=${LAYOUT}`,
    )
  })
})
