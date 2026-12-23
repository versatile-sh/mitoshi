import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { boardParts } from '../../app/pages'
import { BoardPane } from './BoardPane'
import { panels } from './catalog'
import { kinds } from './known'
import { openSample } from './sample.fixture'
import { createStage } from './stage'

const TITLE = / id="pane-p-title"[^>]*>(.*?)</s

const whatTheyShowNow = {
  'slow-repos': 'Duration over time',
  'queue-load': 'macos',
  'interface-trend': 'Controls in use',
}

const paneOf = (panel: string) => (
  <BoardPane
    id="p"
    panel={panel}
    repo={undefined}
    isHidden={false}
    stage={createStage(kinds, vi.fn(), vi.fn())}
    isFolded={false}
    isWhole={false}
    isCovered={false}
    isAlone={false}
    isEdited={false}
    oneColumn={false}
    change={vi.fn()}
  />
)

describe('the name of a panel in the gallery', () => {
  beforeAll(async () => {
    await Promise.all(Object.values(boardParts).map((part) => part.warm()))
  }, 60_000)
  afterAll(() => {
    vi.unstubAllGlobals()
    setTransport(createTransport('demo'))
  })

  it('is its title on a dashboard, or the title says what the panel shows just now', async () => {
    const draw = openSample('/?demo&tab=dashboard')
    const drawn = await Promise.all(
      Object.keys(panels).map(async (id) => [id, TITLE.exec(await draw(paneOf(id)))?.[1]]),
    )
    const names = Object.fromEntries(Object.entries(panels).map(([id, { title }]) => [id, title]))
    expect(Object.fromEntries(drawn)).toEqual({ ...names, ...whatTheyShowNow })
  }, 60_000)
})
