import {
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react'

const OVER = 8
const CODE_ROW_PX = 20
const FALLBACK_ROW_PX = 36
const KEEP_ROWS = 2

type Box = { rows: number; row: number }

const pixels = (length: string): number => {
  const n = parseFloat(length)
  if (!Number.isFinite(n) || n <= 0) return FALLBACK_ROW_PX
  if (!length.endsWith('rem')) return n
  return n * (parseFloat(getComputedStyle(document.documentElement).fontSize) || 16)
}

/** The rows of a window over a long list: the first and the one after the last to draw. */
export const windowOf = (top: number, box: Box, count: number): [from: number, to: number] => {
  const first = Math.floor(top / box.row)
  const from = Math.max(0, Math.min(first, count - box.rows) - OVER)
  return [from, Math.min(count, Math.max(0, first) + box.rows + OVER)]
}

/** Where to scroll so that a row is in sight with its neighbours, or null when it is. */
export const scrollFor = (at: number, top: number, box: Box, count: number): number | null => {
  const first = top / box.row
  const seen = at >= first + (at === 0 ? 0 : 0.5) && at + 1 <= first + box.rows - (at === count - 1 ? 0 : 0.5)
  if (seen || at < 0) return null
  const near = at < first ? at - KEEP_ROWS : at + 1 + KEEP_ROWS - box.rows
  const far = at < first - box.rows || at > first + 2 * box.rows
  return Math.max(0, (far ? at - Math.floor(box.rows / 2) : near) * box.row)
}

/** The height of a list of rows. One that scrolls ends with the part of a row that it shows too much, so the first row in sight is whole at the end too. */
export const heightOf = (count: number, row: number, seen: number): number =>
  count * row + (count * row > seen ? seen % row : 0)

export type RowsProps<T> = {
  label: string
  items: readonly T[]
  picked: number
  seen?: number
  code?: boolean
  now?: number
  rowClass?: (item: T, i: number) => string
  onPick?: (i: number) => void
  children: (item: T, i: number) => ReactNode
}

/** A list of rows of one height that draws only those in sight, however many there are. `picked` is the row that is chosen, `seen` the one to keep in sight when it changes, and `now` puts the line of the present moment over a row. */
export const Rows = <T,>({
  label,
  items,
  picked,
  seen = picked,
  code = false,
  now = -1,
  rowClass,
  onPick,
  children,
}: RowsProps<T>) => {
  const id = useId()
  const el = useRef<HTMLDivElement | null>(null)
  const [box, setBox] = useState({ rows: 0, row: code ? CODE_ROW_PX : FALLBACK_ROW_PX, tall: 0 })
  const [first, setFirst] = useState(0)
  const count = items.length

  const measure = useCallback(
    (node: HTMLDivElement | null) => {
      el.current = node
      if (!node || typeof ResizeObserver === 'undefined') return undefined
      const read = () => {
        const row = code
          ? CODE_ROW_PX
          : pixels(getComputedStyle(node).getPropertyValue('--row-height').trim())
        const tall = node.clientHeight
        setBox((b) => (b.tall === tall && b.row === row ? b : { rows: Math.ceil(tall / row), row, tall }))
      }
      const watch = new ResizeObserver(read)
      watch.observe(node)
      read()
      return () => {
        watch.disconnect()
        el.current = null
      }
    },
    [code],
  )

  const measured = box.rows > 0
  useLayoutEffect(
    function keepRowInSight() {
      const node = el.current
      if (!node || !measured) return
      const to = scrollFor(
        seen,
        node.scrollTop,
        { rows: Math.floor(node.clientHeight / box.row), row: box.row },
        count,
      )
      if (to !== null) node.scrollTop = to
    },
    [seen, measured, box.row, count],
  )

  const move = (e: KeyboardEvent<HTMLDivElement>) => {
    if (!onPick || e.metaKey || e.ctrlKey || e.altKey) return
    const page = Math.max(1, box.rows - KEEP_ROWS)
    const to: Record<string, number> = {
      ArrowDown: picked + 1,
      ArrowUp: picked === -1 ? count - 1 : picked - 1,
      PageDown: picked + page,
      PageUp: picked - page,
      Home: 0,
      End: count - 1,
    }
    const next = Object.hasOwn(to, e.key) ? to[e.key] : undefined
    if (next === undefined) return
    e.preventDefault()
    onPick(Math.min(count - 1, Math.max(0, next)))
  }

  const [from, to] = windowOf(first * box.row, box, count)
  const drawn = items.slice(from, to)
  return (
    <div
      ref={measure}
      className={code ? 'replay-rows is-code mono' : 'replay-rows'}
      {...(onPick
        ? {
            role: 'listbox',
            tabIndex: 0,
            'aria-label': label,
            'aria-activedescendant': picked >= from && picked < to ? `${id}-${picked}` : undefined,
          }
        : { role: 'group', tabIndex: 0, 'aria-label': label })}
      onKeyDown={move}
      onScroll={(e) => setFirst(Math.floor(e.currentTarget.scrollTop / box.row))}
    >
      <div
        className="replay-rows-all"
        style={{ blockSize: heightOf(count, box.row, box.tall), paddingBlockStart: from * box.row }}
      >
        {drawn.map((item, k) => {
          const i = from + k
          const on = i === picked
          return (
            <div
              key={i}
              id={`${id}-${i}`}
              className={[
                'replay-row',
                on ? 'is-picked' : '',
                i === now ? 'is-now' : '',
                rowClass?.(item, i) ?? '',
              ]
                .filter(Boolean)
                .join(' ')}
              style={{ blockSize: box.row }}
              {...(onPick
                ? {
                    role: 'option',
                    'aria-selected': on,
                    'aria-setsize': count,
                    'aria-posinset': i + 1,
                    onClick: () => onPick(i),
                  }
                : {})}
            >
              {children(item, i)}
            </div>
          )
        })}
      </div>
    </div>
  )
}
