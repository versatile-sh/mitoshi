import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import first from '../../../public/demo/run/e2e/replay/0ef939e04599f4ddb32434e9b72bf79e.json'
import third from '../../../public/demo/run/e2e/replay/44db60526874461f2d9192e519062157.json'
import type { ReplayFocus } from '../../app/replayFocus'
import { createStore } from '../../app/store'
import { readReplay } from './read'
import type { ReplayKey } from './replayApi'
import { replay, step } from './testData'
import type { Replay } from './types'
import { Viewer } from './Viewer'

vi.stubGlobal('location', { pathname: '/', search: '' })

const key: ReplayKey = { repo: 'o/r', id: 9, attempt: 1, test: 'ab12', media: 'cd34' }

const draw = (shown: Replay, focus: ReplayFocus = { step: 0 }, other?: Replay): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <Viewer
        main={{ replay: shown, key, name: 'Attempt 3' }}
        other={other ? { replay: other, key: { ...key, media: 'ef56' }, name: 'Attempt 1' } : null}
        focus={focus}
        onFocus={() => {}}
      />
    </Provider>,
  )

const frames = (out: string): string[] => out.match(/<iframe[^>]*>/g) ?? []

describe('the viewer of a replay', () => {
  const failed = readReplay(third)

  it('opens at the step that failed, with its page after it', () => {
    const out = draw(failed)
    expect(out).toMatch(/aria-valuetext="[^"]*toHaveText/)
    expect(frames(out)).toHaveLength(1)
  })

  it('shows a page only in a frame without scripts, origin, keyboard or referrer', () => {
    for (const frame of [...frames(draw(failed)), ...frames(draw(failed, { step: 15 }, readReplay(first)))]) {
      expect(frame).toContain('sandbox=""')
      expect(frame).toContain('tabindex="-1"')
      expect(frame).toContain('referrerPolicy="no-referrer"')
      expect(frame).toMatch(/src="\/demo\/run\/e2e\/replay\/\w+\/page-\d+\.html"/)
      expect(frame).not.toMatch(/srcdoc|allow=/i)
    }
  })

  it('draws no page before it knows how large its stage is, so none lies over what is beside it', () => {
    expect(draw(failed)).toContain('class="replay-canvas" style="inline-size:0;block-size:0"')
  })

  it('takes the step, the side and the list from the address', () => {
    const out = draw(failed, { step: 15, before: true, pane: 'network' })
    expect(out).toContain('/shop.css')
    expect(out).toMatch(/aria-valuetext="[^"]*Click/)
    expect(frames(out)[0]).toContain(`page-${failed.steps[14]?.before}.html`)
  })

  it('puts two attempts beside each other and lists what differs', () => {
    const out = draw(failed, { step: 0, pane: 'differences' }, readReplay(first))
    expect(frames(out)).toHaveLength(2)
    expect(out).toContain('Attempt 1')
    expect(out).toContain('Differences')
  })

  it('says what a recording lacks in the place where it would be', () => {
    const bare = replay({
      tool: 'cypress',
      steps: [step({ name: 'click', error: 'no such element' })],
      failed: 1,
      missing: ['pages', 'frames', 'console', 'requests', 'source'],
    })
    expect(draw(bare)).toContain('This recording has no pages.')
    expect(draw(bare)).toContain('This recording has no pictures of the screen.')
    expect(draw(bare, { step: 0, pane: 'console' })).toContain('This recording has no console messages.')
    expect(draw(bare, { step: 0, pane: 'network' })).toContain('This recording has no requests.')
    expect(draw(bare, { step: 0, pane: 'source' })).toContain('This recording has no source files.')
  })

  it('escapes what the test and its page wrote', () => {
    const evil = '<img src=x onerror=alert(1)>'
    const out = draw(
      replay({ steps: [step({ name: evil, target: evil, error: evil })], failed: 1, errors: [evil] }),
    )
    expect(out).toContain('&lt;img')
    expect(out).not.toContain('<img src=x')
  })

  it('opens a recording without a single step', () => {
    const out = draw(replay())
    expect(out).toContain('No step')
    expect(out).toContain('This recording has no steps.')
    expect(out).not.toContain('is not in')
  })
})
