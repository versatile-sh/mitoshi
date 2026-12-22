import { useRef, useState, type FocusEvent, type KeyboardEvent, type PointerEvent } from 'react'
import { plural } from '../../lib/format'
import { Icon, Tooltip } from '../../ui'
import { controlTitle, roleText, markLabel, markOf } from './derive'
import { stackOf, stepOf, type Drawn, type Scene } from './mapMath'
import type { Box, MapControl } from './types'

const EDGE_PX = 40

type Size = readonly [number, number]

const placed = ([x, y, w, h]: Box, [width, height]: Size) => ({
  ['--x' as string]: `${(100 * x) / width}%`,
  ['--y' as string]: `${(100 * y) / height}%`,
  ['--w' as string]: `${(100 * w) / width}%`,
  ['--h' as string]: `${(100 * h) / height}%`,
})

/** What a control is and what is known about it, in one line for a tooltip and a screen reader. */
export const controlWords = (c: MapControl): string =>
  [
    `${controlTitle(c)}, ${roleText(c.role)}`,
    c.tests > 0 ? `used by ${plural(c.tests, 'test')}` : 'not used by a test',
    c.state === 'new' ? 'new' : '',
    c.lost ? 'a test used it in the base run' : '',
    c.problems.length > 0 ? plural(c.problems.length, 'accessibility problem') : '',
  ]
    .filter(Boolean)
    .join(', ')

type Handlers = {
  onPointerEnter: (e: PointerEvent<HTMLElement>) => void
  onPointerLeave: () => void
  onFocus: (e: FocusEvent<HTMLElement>) => void
  onBlur: () => void
}

type BoxesProps = {
  drawn: readonly Drawn[]
  size: Size
  chosen: string | undefined
  active: string | undefined
  kept: ReadonlySet<string> | null
  on: Handlers
}

const Boxes = ({ drawn, size, chosen, active, kept, on }: BoxesProps) => {
  const stack = stackOf(drawn)
  return drawn.map(({ control: c, box }) => (
    <div
      key={c.id}
      role="option"
      aria-selected={c.id === chosen}
      aria-label={controlWords(c)}
      tabIndex={c.id === active ? 0 : -1}
      data-control={c.id}
      className={['ui-box', `is-${markOf(c)}`, kept && !kept.has(c.id) && c.id !== chosen ? 'is-dim' : '']
        .filter(Boolean)
        .join(' ')}
      style={{ ...placed(box, size), zIndex: stack.get(c.id) }}
      {...on}
    >
      <span className="ui-box-name" aria-hidden>
        {controlTitle(c)}
      </span>
      {c.problems.length > 0 ? (
        <span className="ui-box-problem" aria-hidden>
          <Icon name="alert" size={12} />
        </span>
      ) : null}
    </div>
  ))
}

const idOf = (at: EventTarget): string | undefined =>
  at instanceof Element ? at.closest<HTMLElement>('[data-control]')?.dataset['control'] : undefined

/** Marks of the map with their meaning, which the lists use too. */
export const MapKey = ({ problems }: { problems: boolean }) => (
  <ul className="ui-map-key">
    <li>
      <span className="ui-key is-used" aria-hidden /> {markLabel.used}
    </li>
    <li>
      <span className="ui-key is-unused" aria-hidden /> {markLabel.unused}
    </li>
    {problems ? (
      <li>
        <Icon name="alert" size={12} className="ui-key-problem" /> Accessibility problem
      </li>
    ) : null}
  </ul>
)

export type ViewMapProps = {
  label: string
  scene: Pick<Scene, 'drawn' | 'behind' | 'size' | 'screen'>
  chosen: string | undefined
  kept: ReadonlySet<string> | null
  onChoose: (id: string) => void
}

/** The controls of a view as boxes in their real places: filled when a test used one, dashed when none did. It is one stop for the keyboard; inside it the arrows go from box to box and Enter chooses. The page under an open dialog or menu stays faint behind it, and `kept` are the boxes that stay strong. */
export const ViewMap = ({ label, scene, chosen, kept, onChoose }: ViewMapProps) => {
  const { drawn, behind, size } = scene
  const ends = scene.screen.viewport[1]
  const root = useRef<HTMLDivElement>(null)
  const [last, setLast] = useState<string>()
  const [told, setTold] = useState('')
  const here = [last, chosen].find((id) => drawn.some((d) => d.control.id === id))
  const active = here ?? drawn[0]?.control.id
  const ring = drawn.find((d) => d.control.id === chosen)
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return
    const id = idOf(e.target)
    if (id && (e.key === 'Enter' || e.key === ' ')) {
      e.preventDefault()
      onChoose(id)
      return
    }
    const next = stepOf(drawn, id, e.key)
    if (!next) return
    e.preventDefault()
    setLast(next.control.id)
    const box = root.current?.querySelector<HTMLElement>(`[data-control="${CSS.escape(next.control.id)}"]`)
    box?.focus({ preventScroll: true })
    box?.scrollIntoView({ block: 'nearest' })
  }
  return (
    <Tooltip title={told || label}>
      {(bind) => {
        const tell = (el: Element) => {
          const found = drawn.find((d) => d.control.id === idOf(el))
          if (found) setTold(controlWords(found.control))
        }
        return (
          <div
            className="ui-map"
            style={{ ['--map-width' as string]: `${size[0]}px`, aspectRatio: `${size[0]} / ${size[1]}` }}
          >
            {behind.map(({ control: c, box }) => (
              <span key={c.id} className="ui-box is-behind" style={placed(box, size)} aria-hidden />
            ))}
            <div
              ref={root}
              className="ui-map-boxes"
              role="listbox"
              aria-label={label}
              onKeyDown={onKeyDown}
              onClick={(e) => {
                const id = idOf(e.target)
                if (!id) return
                setLast(id)
                onChoose(id)
              }}
            >
              <Boxes
                drawn={drawn}
                size={size}
                chosen={chosen}
                active={active}
                kept={kept}
                on={{
                  onPointerEnter: (e) => {
                    tell(e.currentTarget)
                    bind.onPointerEnter(e)
                  },
                  onPointerLeave: bind.onPointerLeave,
                  onFocus: (e) => {
                    tell(e.currentTarget)
                    bind.onFocus(e)
                  },
                  onBlur: bind.onBlur,
                }}
              />
            </div>
            {ring ? (
              <span
                key={ring.control.id}
                className="ui-box-ring"
                style={placed(ring.box, size)}
                aria-hidden
              />
            ) : null}
            {size[1] > ends + EDGE_PX ? (
              <span
                className="ui-map-fold"
                style={{ insetBlockStart: `${(100 * ends) / size[1]}%` }}
                aria-hidden
              >
                <span>The first screen ends here</span>
              </span>
            ) : null}
          </div>
        )
      }}
    </Tooltip>
  )
}
