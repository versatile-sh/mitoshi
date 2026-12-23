import { renderToStaticMarkup } from 'react-dom/server'
import type { ReactNode } from 'react'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { useLock } from './lock'
import { SaveBar } from './SaveBar'
import { Setting, Standing } from './Setting'
import { Sheet } from './Sheet'

const inSheet = (locked: string, row: ReactNode): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'local', repos: [] }}>
        <Sheet tab="display" locked={locked}>
          {row}
        </Sheet>
      </ConfigProvider>
    </Provider>,
  )

const inDemo = (row: ReactNode): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'demo', repos: [] }}>
        <DemoSheet>{row}</DemoSheet>
      </ConfigProvider>
    </Provider>,
  )

const DemoSheet = ({ children }: { children: ReactNode }) => (
  <Sheet tab="orgs" locked={useLock()} foot={<SaveBar changes={0} saving={false} onDiscard={() => {}} />}>
    {children}
  </Sheet>
)

const zone = (
  <Setting id="timezone" label="Time zone" help="For every time of day." opens>
    <button type="button">UTC</button>
  </Setting>
)

describe('Setting', () => {
  it('is one label around its text and its control when it opens a list, so the text is a click target', () => {
    expect(renderToStaticMarkup(zone)).toMatch(/^<label id="set-timezone" class="st-row">.*<button/)
  })

  it('names its control when it has one with an id', () => {
    const out = renderToStaticMarkup(
      <Setting id="fast" label="Check" htmlFor="number-fast">
        <input id="number-fast" />
      </Setting>,
    )
    expect(out).toContain('<label class="st-name" for="number-fast">Check</label>')
  })

  describe('when nothing in the section can change', () => {
    it('disables the control and says why in the head, not again beside it', () => {
      const out = inSheet('This server is read only.', zone)
      expect(out).toMatch(/<fieldset class="st-off" disabled="">/)
      expect(out).not.toContain('<label id="set-timezone"')
      expect(out).toMatch(/<span class="st-lock">.*This server is read only\./)
      expect(out).not.toContain('st-aside')
    })
  })

  describe('in the demo', () => {
    it('says once that nothing is saved, and offers no Save', () => {
      const out = inDemo(zone)
      expect(out.match(/<span class="st-lock">/g)).toHaveLength(1)
      expect(out).toContain('The demo is read only')
      expect(out).not.toContain('Discard')
    })

    it('leaves a setting of this browser to the person', () => {
      const out = inDemo(
        <Setting id="browser-cache" label="Cache" mine>
          <button type="button">Clear</button>
        </Setting>,
      )
      expect(out).not.toContain('<fieldset')
    })
  })

  it('says beside the control why it alone cannot change', () => {
    const out = inSheet(
      '',
      <Setting id="fast" label="Check" off="Set by --fast.">
        <input />
      </Setting>,
    )
    expect(out).toContain('<div class="st-aside">Set by --fast.</div>')
    expect(out).toMatch(/<fieldset class="st-off" disabled="">/)
  })
})

const show = (props: Parameters<typeof Standing>[0]): string =>
  renderToStaticMarkup(<Standing facts="Default 10" onReset={() => {}} {...props} />)

describe('Standing', () => {
  it('offers the way back only from a value that somebody changed', () => {
    expect(show({})).not.toContain('Use the default')
    expect(show({ custom: true })).toContain('Use the default')
  })

  it('says what is in force while the box holds something else', () => {
    const out = show({ was: '10', custom: true })
    expect(out.replace(/<[^>]+>/g, '')).toContain('Not saved, was 10')
    expect(out).toContain('Undo')
    expect(out).not.toContain('Use the default')
  })

  it('takes no room when there is nothing to say', () => {
    expect(renderToStaticMarkup(<Standing />)).toBe('')
  })

  it('puts what is wrong before everything else', () => {
    const out = show({ error: 'Only whole numbers.', was: '10' })
    expect(out).not.toContain('Not saved')
    expect(out).toContain('Undo')
  })
})

const bar = (props: Partial<Parameters<typeof SaveBar>[0]>): string =>
  renderToStaticMarkup(<SaveBar changes={0} saving={false} onDiscard={() => {}} {...props} />)

describe('SaveBar', () => {
  it('waits while there is nothing to save, or something that cannot be saved', () => {
    expect(bar({})).toMatch(/btn-primary" disabled=""/)
    expect(bar({ changes: 2, wrong: 1 })).toMatch(/btn-primary" disabled=""/)
    expect(bar({ changes: 2, wrong: 1 })).toContain('1 value cannot be saved yet')
    expect(bar({ missing: 'Give it a name', fresh: true })).toMatch(/btn-primary" disabled=""/)
  })

  it('offers the way to a value that cannot be saved, which may be out of sight', () => {
    expect(bar({ changes: 2, wrong: 1 })).toContain('Show it')
    expect(bar({ changes: 2 })).not.toContain('Show it')
  })

  it('counts what waits and lets it go or stay', () => {
    const out = bar({ changes: 1 })
    expect(out).toContain('1 change not saved')
    expect(out).not.toContain('disabled')
  })

  it('keeps the two buttons in every state, so nothing beside them moves', () => {
    for (const state of [{}, { changes: 1 }, { saving: true }, { saved: 'Saved.' }, { problem: 'No.' }])
      expect(bar(state).match(/<button/g)).toHaveLength(2)
  })
})
