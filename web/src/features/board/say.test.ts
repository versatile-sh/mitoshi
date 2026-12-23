import { describe, expect, it } from 'vite-plus/test'
import type { Node } from '../../lib/board'
import { laidOut } from '../../lib/boardLayout'
import { kinds } from './known'
import { saidOfSize } from './say'

const room = { w: 100, h: 50 }
const stage = {
  room: () => room,
  would: (root: Node) => laidOut(root, room, { ...kinds, gap: 0, bar: 2 }),
}

describe('the size of a panel in words', () => {
  it('is what the screen shows, also of a figure that has only the height it needs', () => {
    const root: Node = {
      dir: 'column',
      size: 1,
      parts: [
        { id: 'cost', panel: 'cost', size: 0.5 },
        { id: 'attention', panel: 'attention', size: 0.5 },
      ],
    }
    expect(saidOfSize(stage, root, 'cost')).toBe('Estimated cost has 100% of the width and 12% of the height')
    expect(saidOfSize(stage, root, 'attention')).toBe(
      'Needs attention has 100% of the width and 88% of the height',
    )
  })
})
