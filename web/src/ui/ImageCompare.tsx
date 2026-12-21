import { useState, type ReactNode } from 'react'
import { MediaBox } from './MediaBox'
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

const Part = ({ title, image }: { title: string; image: CompareImage | null }) => (
  <figure className="ic-part">
    {image && image.off === undefined ? (
      <MediaBox key={image.src} kind="image" src={image.src} name={`${title}: ${image.name}`} />
    ) : (
      <span className="media-box is-off">
        <span className="media-off">{image?.off ?? 'The report has no such image.'}</span>
      </span>
    )}
    <figcaption>{title}</figcaption>
  </figure>
)

const usable = (i: CompareImage | null): i is CompareImage => i !== null && i.off === undefined

/** The expected and the actual screenshot of a visual check: side by side, one over the other behind a slider, or the difference alone. */
export const ImageCompare = ({ label, expected, actual, diff, actions }: ImageCompareProps) => {
  const [mode, setMode] = useState<Mode>('side')
  const [at, setAt] = useState(START)
  const both = usable(expected) && usable(actual)
  const options: { value: Mode; label: string }[] = [
    { value: 'side', label: 'Side by side' },
    ...(both ? [{ value: 'slider' as const, label: 'Slider' }] : []),
    ...(diff ? [{ value: 'diff' as const, label: 'Difference' }] : []),
  ]
  return (
    <div className="ic" role="group" aria-label={label}>
      <div className="ic-bar">
        <Segmented<Mode> label="Comparison view" value={mode} options={options} onChange={setMode} />
        {actions}
      </div>
      {mode === 'slider' && both ? (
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
      ) : mode === 'diff' ? (
        <Part title="Difference" image={diff} />
      ) : (
        <div className="ic-pair">
          <Part title="Expected" image={expected} />
          <Part title="Actual" image={actual} />
        </div>
      )}
    </div>
  )
}
