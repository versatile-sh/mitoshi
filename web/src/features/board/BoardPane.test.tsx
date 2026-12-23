import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { place } from '../../app/address'
import { openBrowser } from '../../app/address.fixture'
import { ConfigProvider } from '../../app/config'
import { ShownPlaceProvider } from '../../app/route'
import { createStore } from '../../app/store'
import { BoardPane } from './BoardPane'
import { kinds } from './known'
import { createStage } from './stage'

type On = { isWhole?: boolean; isEdited?: boolean; oneColumn?: boolean }

const buttonsOf = (panel: string, on: On = {}): string[] => {
  openBrowser('/?tab=dashboard')
  const html = renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'local', repos: [] }}>
        <ShownPlaceProvider value={place()}>
          <BoardPane
            id="p"
            panel={panel}
            repo={undefined}
            isHidden
            stage={createStage(kinds, vi.fn(), vi.fn())}
            isFolded={false}
            isWhole={false}
            isCovered={false}
            isAlone={false}
            isEdited={false}
            oneColumn={false}
            change={vi.fn()}
            {...on}
          />
        </ShownPlaceProvider>
      </ConfigProvider>
    </Provider>,
  )
  return [...html.matchAll(/aria-label="((?:Maximise|Minimise|Restore) [^"]+)"/g)].map(
    ([, text = '']) => text,
  )
}

afterEach(() => vi.unstubAllGlobals())

describe('the buttons beside the menu of a panel', () => {
  it('maximise and minimise a chart and a list', () => {
    expect(buttonsOf('failure-trend')).toEqual([
      'Maximise Failure rate over time',
      'Minimise Failure rate over time',
    ])
    expect(buttonsOf('attention')).toEqual(['Maximise Needs attention', 'Minimise Needs attention'])
  })

  it('are left out of a figure, which is one line, until it covers the board', () => {
    expect(buttonsOf('failure-rate')).toEqual([])
    expect(buttonsOf('failure-rate', { isWhole: true })).toEqual([
      'Restore Failure rate',
      'Minimise Failure rate',
    ])
  })

  it('are left out while the board is edited, and on a phone', () => {
    expect(buttonsOf('attention', { isEdited: true })).toEqual([])
    expect(buttonsOf('attention', { oneColumn: true })).toEqual([])
  })
})
