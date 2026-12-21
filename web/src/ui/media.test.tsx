import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { AttemptStrip, type AttemptItem } from './AttemptStrip'
import { ImageCompare } from './ImageCompare'
import { MediaBox } from './MediaBox'
import { MediaViewer } from './MediaViewer'
import { tabIds } from './Tabs'

const html = (node: ReactNode): string => renderToStaticMarkup(node)

const attempts: AttemptItem[] = [
  { value: '0', label: 'Attempt 1', detail: 'Failed, 7.4s', icon: 'x', tone: 'danger' },
  { value: '1', label: 'Attempt 2', detail: 'Passed, 2.0s', icon: 'check', tone: 'ok' },
]

describe('AttemptStrip', () => {
  const out = html(
    <AttemptStrip label="Attempts" base="attempt" value="1" attempts={attempts} onChange={() => {}} />,
  )

  it('is a tab list with one tab stop, on the open attempt', () => {
    expect(out).toContain('role="tablist"')
    expect(out.match(/tabindex="0"/g)).toHaveLength(1)
    expect(out).toMatch(/aria-selected="true" tabindex="0"[^>]*>.*Attempt 2/)
  })

  it('names the result of each attempt in words and points at its panel', () => {
    expect(out).toContain('Failed, 7.4s')
    expect(out).toContain('Passed, 2.0s')
    expect(out).toContain(`aria-controls="${tabIds('attempt', '1').panel}"`)
  })
})

describe('MediaBox', () => {
  it('names an image and a video, and plays neither by itself', () => {
    expect(html(<MediaBox kind="image" src="a.webp" name="cart.png" />)).toContain('alt="cart.png"')
    const video = html(<MediaBox kind="video" src="a.webm" name="run.webm" />)
    expect(video).toContain('aria-label="run.webm"')
    expect(video).not.toContain('autoplay')
  })
})

describe('MediaViewer', () => {
  const out = html(
    <MediaViewer
      label="Screenshots"
      items={[
        { id: '1', kind: 'image', name: 'cart.png', src: 'a.webp' },
        { id: '2', kind: 'video', name: 'run.webm', src: 'b.webm', off: 'GitHub has deleted this artifact.' },
      ]}
    />,
  )

  it('opens each item from a button that announces a dialog', () => {
    expect(out.match(/aria-haspopup="dialog"/g)).toHaveLength(1)
  })

  it('keeps the box of an item that cannot be shown, says why and never asks for its bytes', () => {
    expect(out).toContain('GitHub has deleted this artifact.')
    expect(out).not.toContain('b.webm')
  })
})

const image = (name: string) => ({ name, src: `${name}.webp` })

const compare = (over: Partial<Parameters<typeof ImageCompare>[0]> = {}): string =>
  html(
    <ImageCompare
      label="Home"
      expected={image('expected')}
      actual={image('actual')}
      diff={image('diff')}
      {...over}
    />,
  )

describe('ImageCompare', () => {
  it('opens side by side and offers the slider and the difference', () => {
    const out = compare()
    expect(out).toContain('alt="Expected: expected"')
    expect(out).toContain('alt="Actual: actual"')
    for (const mode of ['Side by side', 'Slider', 'Difference']) expect(out).toContain(mode)
  })

  it('offers only the views its images allow', () => {
    expect(compare({ diff: null })).not.toContain('Difference')
    expect(compare({ expected: null })).not.toContain('Slider')
    expect(compare({ expected: null })).toContain('The report has no such image.')
    expect(compare({ actual: { ...image('actual'), off: 'Expired.' } })).toContain('Expired.')
  })
})
