import { useState, type CSSProperties, type ReactNode } from 'react'
import { partsOf, sameScale, type Cut, type Size } from './composite'
import { MediaBox } from './MediaBox'
import { Note } from './Note'
import { Segmented } from './Segmented'
import './media.css'

export type CompareImage = { name: string; src: string; off?: string; composite?: boolean }

export type ImageCompareProps = {
  label: string
  expected: CompareImage | null
  actual: CompareImage | null
  diff: CompareImage | null
  children: (views: ReactNode, pictures: ReactNode) => ReactNode
}

type Images = Pick<ImageCompareProps, 'expected' | 'actual' | 'diff'>

type Mode = 'side' | 'slider' | 'diff'

type Sizes = Readonly<Record<string, Size | null>>

type View = { image: CompareImage; veiled?: boolean; cut?: { part: Cut; file: Size } }

type Views = Record<keyof Images, View | null>

const START = 50

const usable = (i: CompareImage | null): i is CompareImage => i !== null && i.off === undefined

const whole = (i: CompareImage | null): View | null => (usable(i) ? { image: i } : null)

/** What each view shows: the three files of a comparison, or the parts of one file that holds them all. Such a file stays unseen until its size and that of the baseline are known. */
const viewsOf = ({ expected, actual, diff }: Images, sizes: Sizes): Views => {
  const files = { expected: whole(expected), actual: whole(actual), diff: whole(diff) }
  if (!usable(diff) || !diff.composite) return files
  const file = sizes[diff.src]
  const baseline = usable(expected) ? sizes[expected.src] : null
  if (file === null) return files
  if (file === undefined || baseline === undefined) {
    const veiled = { image: diff, veiled: true }
    return { expected: files.expected ?? veiled, actual: files.actual ?? veiled, diff: veiled }
  }
  const parts = partsOf(file, baseline)
  if (parts === null) return files
  const part = (cut: Cut): View => ({ image: diff, cut: { part: cut, file } })
  const alike = baseline !== null && sameScale(baseline, parts.expected) === null
  return {
    expected: alike ? files.expected : part(parts.expected),
    actual: files.actual ?? part(parts.actual),
    diff: part(parts.diff),
  }
}

/** Two pictures of one check at one scale, also when the page grew between them. */
const atOneScale = (a: View, b: View, sizes: Sizes): [View, View] => {
  const [one, two] = [sizes[a.image.src], sizes[b.image.src]]
  const part = one && two && !a.cut && !b.cut ? sameScale(one, two) : null
  return part && one && two
    ? [
        { ...a, cut: { part, file: one } },
        { ...b, cut: { part, file: two } },
      ]
    : [a, b]
}

const sizeOf = ({ image, cut }: View, sizes: Sizes): Size | null =>
  (image.composite ? cut?.part : sizes[image.src]) ?? null

const inWords = (s: Size | null): string => (s ? `${s.width} x ${s.height}` : '')

/** A picture on its own takes its own shape, as wide as the window can show whole, or the full width when it is a tall page. */
const largeStyle = (s: Size | null): CSSProperties =>
  s ? { ['--shape' as string]: s.width / s.height, ['--own' as string]: `${s.width}px` } : {}

const largeClass = (s: Size | null): string => (s && s.height > s.width ? 'ic-large is-tall' : 'ic-large')

/** One line per reason, with the images it holds back. */
const whyAbsent = (images: Record<string, readonly [CompareImage | null, View | null]>): string[] => {
  const titles = new Map<string, string[]>()
  for (const [title, [image, view]] of Object.entries(images))
    if (view === null) {
      const why = image?.off ?? 'The report has no such image.'
      titles.set(why, [...(titles.get(why) ?? []), title])
    }
  return [...titles].map(([why, of]) => `${of.join(', ')}: ${why}`)
}

/** The expected and the actual screenshot of a visual check: side by side, one over the other behind a slider, or the difference alone. Its child places the switch of these views and the pictures. An image that cannot be shown is one line that says why, and the views it needs are not offered. */
export const ImageCompare = ({ label, children, ...images }: ImageCompareProps) => {
  const [mode, setMode] = useState<Mode>('side')
  const [at, setAt] = useState(START)
  const [sizes, setSizes] = useState<Sizes>({})
  const measure = (src: string, size: Size | null) =>
    setSizes((known) => (known[src] === undefined ? { ...known, [src]: size } : known))
  const { expected, actual, diff } = viewsOf(images, sizes)
  const one = actual ? 'Actual' : 'Expected'
  const both = expected && actual ? atOneScale(expected, actual, sizes) : null
  const options: { value: Mode; label: string }[] = [
    ...(expected || actual ? [{ value: 'side' as const, label: both ? 'Side by side' : one }] : []),
    ...(both ? [{ value: 'slider' as const, label: 'Slider' }] : []),
    ...(diff ? [{ value: 'diff' as const, label: 'Difference' }] : []),
  ]
  const view = options.find((o) => o.value === mode)?.value ?? options[0]?.value
  const absent = whyAbsent({
    Expected: [images.expected, expected],
    Actual: [images.actual, actual],
    ...(images.diff ? { Difference: [images.diff, diff] } : {}),
  })
  const box = (title: string, { image, ...how }: View) => (
    <MediaBox
      key={image.src}
      kind="image"
      src={image.src}
      name={`${title}: ${image.name}`}
      onSize={(size) => measure(image.src, size)}
      {...how}
    />
  )
  const name = (title: string, shown: View) => (
    <span className="ic-name">
      {title}
      <span className="ic-size">{inWords(sizeOf(shown, sizes))}</span>
    </span>
  )
  const half = (title: string, shown: View) => (
    <figure className="ic-part">
      <figcaption>{name(title, shown)}</figcaption>
      {box(title, shown)}
    </figure>
  )
  const alone = (title: string, shown: View | null) => {
    if (!shown) return null
    const size = sizeOf(shown, sizes)
    return (
      <figure className={`ic-part ${largeClass(size)}`} style={largeStyle(size)}>
        <figcaption>{name(options.length > 1 ? '' : title, shown)}</figcaption>
        {box(title, shown)}
      </figure>
    )
  }
  const slider = ([under, over]: [View, View]) => {
    const size = under.cut?.part ?? sizeOf(under, sizes)
    return (
      <div className={`ic-part ${largeClass(size)}`} style={largeStyle(size)}>
        <p className="ic-ends">
          {name('Expected', under)}
          {name('Actual', over)}
        </p>
        <div className="ic-slider" style={{ ['--at' as string]: `${at}%` }}>
          {box('Expected', under)}
          <div className="ic-over">{box('Actual', over)}</div>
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
      </div>
    )
  }
  return children(
    options.length > 1 ? (
      <Segmented<Mode> label="Comparison view" value={view ?? mode} options={options} onChange={setMode} />
    ) : null,
    <div className="ic" role="group" aria-label={label}>
      {view === 'slider' && both ? (
        slider(both)
      ) : view === 'diff' ? (
        <>
          {alone('Difference', diff)}
          {diff?.veiled && expected ? (
            <span className="visually-hidden" aria-hidden>
              {box('Expected', expected)}
            </span>
          ) : null}
        </>
      ) : both ? (
        <div className="ic-pair">
          {half('Expected', both[0])}
          {half('Actual', both[1])}
        </div>
      ) : (
        alone(one, actual ?? expected)
      )}
      {absent.map((why) => (
        <Note key={why} icon="info">
          {why}
        </Note>
      ))}
    </div>,
  )
}
