import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../../app/store'
import type { JobView } from '../../../model/types'
import type { RunCaches } from '../../performance/cacheUses'
import { job } from '../testViews'
import { CanvasNode } from './CanvasNode'
import type { Box } from './plan'

const missed: RunCaches = {
  jobs: [
    {
      jobId: 2,
      name: '',
      state: 'read',
      uses: [
        { step: 3, name: '', action: 'actions/cache', result: 'missed', key: '', sizeBytes: null, ms: null },
      ],
    },
  ],
  pending: 0,
  reason: '',
}

const draw = (jobs: Partial<JobView>[], caches?: RunCaches): string => {
  const box: Box = {
    id: 'race',
    name: 'race',
    legs: jobs.map((j, i) => ({ job: job({ id: i + 1, name: `race (${i})`, ...j }), name: String(i) })),
  }
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <ul>
        <CanvasNode
          box={box}
          at={{ id: 'race', x: 10, y: 20, width: 264, height: 80 }}
          caches={caches}
          drift={0}
          picked={2}
          stop={1}
          after="after build"
          dim={false}
        />
      </ul>
    </Provider>,
  )
}

describe('CanvasNode', () => {
  it('says under a matrix that a cache missed, and leads to the step that found nothing', () => {
    const out = draw([{}, {}], missed)
    expect(out).toMatch(/class="strip-note strip-cache is-miss" data-job="2" data-piece="3"/)
    expect(out).toContain('Open its log in race 1')
  })

  it('gives every job of a matrix a button of its own and marks the picked one', () => {
    const out = draw([{}, {}, {}])
    expect(out.match(/class="cv-leg"/g)).toHaveLength(3)
    expect(out).toMatch(/class="cv-leg" data-job="2" aria-pressed="true"/)
    expect(out.match(/tabindex="0"/gi)).toHaveLength(1)
  })

  it('tells a screen reader what a job waited for', () => {
    expect(draw([{}])).toContain('<span class="visually-hidden">after build</span>')
  })
})
