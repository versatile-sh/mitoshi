import { useState, type ReactNode } from 'react'
import { MediaBox } from './MediaBox'
import { Note } from './Note'
import { Segmented } from './Segmented'
import './media.css'

export type CompareImage = { name: string; src: string; off?: string }

export type ImageCompareProps = {
  label: string
  expected: CompareImage | null
  actual: CompareImage | null
  diff: CompareImage | null
  actions?: ReactNode
}

type Mode = 'side' | 'slider' | 'diff'

const START = 50

const usable = (i: CompareImage | null): i is CompareImage => i !== null && i.off === undefined

const Part = ({ title, image }: { title: string; image: CompareImage | null }) =>
  usable(image) ? (
    <figure className="ic-part">
      <MediaBox key={image.src} kind="image" src={image.src} name={`${title}: ${image.name}`} />
      <figcaption>{title}</figcaption>
    </figure>
  ) : null

/** One line per reason, with the images it holds back. */
const whyAbsent = (images: Record<string, CompareImage | null>): string[] => {
  const titles = new Map<string, string[]>()
  for (const [title, image] of Object.entries(images)) {
    const why = image === null ? 'The report has no such image.' : image.off
    if (why !== undefined) titles.set(why, [...(titles.get(why) ?? []), title])
  }
  return [...titles].map(([why, of]) => `${of.join(', ')}: ${why}`)
}

/** The expected and the actual screenshot of a visual check: side by side, one over the other behind a slider, or the difference alone. An image that cannot be shown is one line that says why, and the views it needs are not offered. */
export const ImageCompare = ({ label, expected, actual, diff, actions }: ImageCompareProps) => {
  const [mode, setMode] = useState<Mode>('side')
  const [at, setAt] = useState(START)
  const both = usable(expected) && usable(actual)
  const one = usable(actual) ? 'Actual' : 'Expected'
  const options: { value: Mode; label: string }[] = [
    ...(usable(expected) || usable(actual)
      ? [{ value: 'side' as const, label: both ? 'Side by side' : one }]
      : []),
    ...(both ? [{ value: 'slider' as const, label: 'Slider' }] : []),
    ...(usable(diff) ? [{ value: 'diff' as const, label: 'Difference' }] : []),
  ]
  const view = options.find((o) => o.value === mode)?.value ?? options[0]?.value
  const absent = whyAbsent({ Expected: expected, Actual: actual, ...(diff ? { Difference: diff } : {}) })
  return (
    <div className="ic" role="group" aria-label={label}>
      {options.length > 1 || actions ? (
        <div className="ic-bar">
          {options.length > 1 ? (
            <Segmented<Mode>
              label="Comparison view"
              value={view ?? mode}
              options={options}
              onChange={setMode}
            />
          ) : null}
          {actions}
        </div>
      ) : null}
      {view === 'slider' && both ? (
        <div className="ic-part">
          <div className="ic-slider" style={{ ['--at' as string]: `${at}%` }}>
            <MediaBox
              key={expected.src}
              kind="image"
              src={expected.src}
              name={`Expected: ${expected.name}`}
            />
            <div className="ic-over">
              <MediaBox key={actual.src} kind="image" src={actual.src} name={`Actual: ${actual.name}`} />
            </div>
            <input
              type="range"
              min={0}
              max={100}
              value={at}
              aria-label="Share of the expected image that is shown"
              aria-valuetext={`${at}% expected, ${100 - at}% actual`}
              onChange={(e) => setAt(Number(e.target.value))}
            />
          </div>
          <p className="ic-ends">
            <span>Expected</span>
            <span>Actual</span>
          </p>
        </div>
      ) : view === 'diff' ? (
        <Part title="Difference" image={diff} />
      ) : both ? (
        <div className="ic-pair">
          <Part title="Expected" image={expected} />
          <Part title="Actual" image={actual} />
        </div>
      ) : (
        <Part title={one} image={usable(actual) ? actual : expected} />
      )}
      {absent.map((why) => (
        <Note key={why} icon="info">
          {why}
        </Note>
      ))}
    </div>
  )
}
