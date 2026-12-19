import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { JobPane } from '../../app/route'
import { createStore } from '../../app/store'
import { job, view } from '../run/testViews'
import { JobSection } from './JobSection'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  useHash: () => '',
}))

vi.stubGlobal('location', { hash: '' })

const render = (pane: JobPane): string => {
  const j = job({ id: 5, name: 'test (test-0)' })
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <JobSection view={view([j])} job={j} drift={0} mode="server" focus={{}} pane={pane} onPane={() => {}} />
    </Provider>,
  )
}

describe('JobSection', () => {
  describe('on the Jobs tab', () => {
    it('offers the per-test view next to the steps', () => {
      const html = render('steps')
      expect(html).toContain('>Steps<')
      expect(html).toContain('>Tests<')
    })

  })
})
