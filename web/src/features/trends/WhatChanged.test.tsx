import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import demo from '../../../public/demo/trends/fleet.json'
import { createStore } from '../../app/store'
import { readFleetTrends } from './fleet'
import { listOf, WhatChanged, type WhatChangedProps } from './WhatChanged'

const fleet = readFleetTrends(demo)
const quiet = { ...fleet, changes: [] }
const everywhere = { repo: false, workflow: false }

vi.stubGlobal('location', { pathname: '/', search: '' })

const drawn = (more: Partial<WhatChangedProps>): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <WhatChanged
        data={fleet}
        first={false}
        stale={false}
        asked={undefined}
        scope={everywhere}
        size="fill"
        csv=""
        onList={() => undefined}
        {...more}
      />
    </Provider>,
  )

describe('the list of Trends', () => {
  it('starts with the changes, and with the comparison when nothing changed', () => {
    expect(listOf(undefined, fleet, everywhere)).toBe('since')
    expect(listOf(undefined, quiet, everywhere)).toBe('workflows')
    expect(listOf('since', quiet, everywhere)).toBe('since')
  })

  it('is about what is left when the page is narrowed', () => {
    expect(listOf('repositories', fleet, { repo: true, workflow: false })).toBe('workflows')
    expect(listOf(undefined, quiet, { repo: false, workflow: true })).toBe('repositories')
    expect(listOf('workflows', fleet, { repo: true, workflow: true })).toBe('since')
  })

  it('offers each list that its place can show, and no choice where there is only one', () => {
    expect(drawn({})).toContain('By repository')
    expect(drawn({ scope: { repo: true, workflow: false } })).not.toContain('By repository')
    expect(drawn({ scope: { repo: false, workflow: true } })).not.toContain('By workflow')
    expect(drawn({ asked: 'since', offered: ['since'] })).not.toContain('Since when')
  })
})
