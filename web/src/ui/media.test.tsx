import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { AttemptStrip, type AttemptItem } from './AttemptStrip'
import { ImageCompare } from './ImageCompare'
import { MediaBox } from './MediaBox'
import { ownName } from './mediaName'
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

const shot = (id: string, name: string) => ({ id, kind: 'image' as const, name, src: `${id}.webp` })
const words = (items: Parameters<typeof MediaViewer>[0]['items']): string[] =>
  [
    ...html(<MediaViewer label="Files" items={items} />).matchAll(
      /class="media-name">(.*?)<\/span><\/button>/g,
    ),
  ].map((m) =>
    (m[1] ?? '')
      .replace(/<svg.*?<\/svg>/g, '')
      .replace(/<[^>]*>/g, ' ')
      .trim(),
  )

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

  it('says why an item cannot be shown and never asks for its bytes', () => {
    expect(out).toContain('GitHub has deleted this artifact.')
    expect(out).not.toContain('b.webm')
  })

  it('starts with the first screenshot and keeps the order of the rest', () => {
    const video = { id: 'v', kind: 'video' as const, name: 'cart.webm', src: 'v.webm' }
    expect(words([video, shot('a', 'a.png'), shot('b', 'b.png')]).map((w) => w.split(/\s+/).at(-1))).toEqual([
      'a.png',
      'cart.webm',
      'b.png',
    ])
  })

  it('says a kind once, and counts the files that have no name of their own', () => {
    expect(words([shot('a', 'screenshot')])).toEqual(['Screenshot'])
    expect(words([shot('a', 'screenshot'), shot('b', 'screenshot.png')])).toEqual([
      'Screenshot 1',
      'Screenshot 2',
    ])
  })

  it('shows six rows under the first picture, and the rest on request', () => {
    const many = Array.from({ length: 10 }, (_, i) => shot(`s${i}`, `s${i}.png`))
    expect(words(many)).toHaveLength(7)
    expect(html(<MediaViewer label="Files" items={many} />)).toContain('Show 3 more')
  })
})

describe('ownName', () => {
  it('is empty when a name only repeats the kind', () => {
    expect(ownName('Video', 'video.webm')).toBe('')
    expect(ownName('Trace', 'trace')).toBe('')
    expect(ownName('Screenshot', 'cart.png')).toBe('cart.png')
  })
})

const image = (name: string) => ({ name, src: `${name}.webp` })
const off = (name: string) => ({ ...image(name), off: 'Expired.' })

const compare = (over: Partial<Parameters<typeof ImageCompare>[0]> = {}): string =>
  html(
    <ImageCompare
      label="Home"
      expected={image('expected')}
      actual={image('actual')}
      diff={image('diff')}
      {...over}
    >
      {(views, pictures) => (
        <>
          {views}
          {pictures}
        </>
      )}
    </ImageCompare>,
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
    expect(compare({ diff: off('diff') })).not.toContain('value="diff"')
  })

  it('shows one image alone, and one line in place of the other', () => {
    const out = compare({ expected: null, diff: null })
    expect(out).toContain('alt="Actual: actual"')
    expect(out).toContain('Expected: The report has no such image.')
    expect(out).not.toContain('role="radiogroup"')
    expect(out.match(/<figure/g)).toHaveLength(1)
  })

  it('offers every view for one file that may hold the three pictures, unseen until its size is known', () => {
    const out = compare({ actual: null, diff: { ...image('all'), composite: true } })
    for (const mode of ['Side by side', 'Slider', 'Difference']) expect(out).toContain(mode)
    expect(out).toMatch(/data-state="loading"><img[^>]*src="all.webp"/)
    expect(out).not.toContain('The report has no such image.')
  })

  it('says a reason once for all the images it holds back', () => {
    const out = compare({ expected: off('a'), actual: off('b'), diff: off('c') })
    expect(out).toContain('Expected, Actual, Difference: Expired.')
    expect(out).not.toContain('<img')
  })
})
