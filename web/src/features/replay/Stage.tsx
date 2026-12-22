import { useEffect, useRef, useState } from 'react'
import { useElementSize } from '../../lib/chart/useElementSize'
import type { Point } from './types'

/** A page of a recording as it is put on the stage; `point` is where the pointer acted on it. */
export type Sheet = { url: string; width: number; height: number; point: Point | null }

type Held = { shown: Sheet | null; coming: Sheet | null }

const MOST_PX = 20_000

const side = (v: number, otherwise: number): number => (v > 0 ? Math.min(v, MOST_PX) : otherwise)

const useSheets = (sheet: Sheet | null) => {
  const [held, setHeld] = useState<Held>({ shown: null, coming: sheet })
  const wanted = held.coming ?? held.shown
  if (sheet?.url !== wanted?.url)
    setHeld(
      sheet === null
        ? { shown: null, coming: null }
        : { shown: held.shown, coming: sheet.url === held.shown?.url ? null : sheet },
    )
  const land = (url: string) =>
    setHeld((h) => (h.coming?.url === url ? { shown: h.coming, coming: null } : h))
  return { ...held, land }
}

const useOwnKeys = (box: { readonly current: HTMLElement | null }): void => {
  useEffect(
    function keepKeys() {
      let timer: ReturnType<typeof setTimeout> | undefined
      const back = () => {
        const at = document.activeElement
        if (at instanceof HTMLIFrameElement && box.current?.contains(at))
          box.current.focus({ preventScroll: true })
      }
      const afterBlur = () => {
        clearTimeout(timer)
        timer = setTimeout(back)
      }
      addEventListener('blur', afterBlur)
      return () => {
        clearTimeout(timer)
        removeEventListener('blur', afterBlur)
      }
    },
    [box],
  )
}

export type StageProps = { sheet: Sheet | null; label: string; actual: boolean; why: string }

/** One page of a recording at the size it was recorded, drawn as large as the stage allows. It is a hostile document: its frame has no script, no origin and no way out. A press in it moves the keyboard there after the blur of the window, so the stage takes it back after that. */
export const Stage = ({ sheet, label, actual, why }: StageProps) => {
  const [size, measure] = useElementSize()
  const box = useRef<HTMLDivElement>(null)
  const { shown, coming, land } = useSheets(sheet)
  useOwnKeys(box)
  const front = shown ?? coming
  const width = side(front?.width ?? 0, 1280)
  const height = side(front?.height ?? 0, 720)
  const scale = actual || size.w === 0 ? 1 : Math.min(1, size.w / width, size.h / height)
  const point = shown && sheet?.url === shown.url ? sheet.point : null
  return (
    <div
      ref={box}
      className={['replay-stage', actual ? 'is-actual' : '', coming ? 'is-coming' : '']
        .filter(Boolean)
        .join(' ')}
      style={{ ['--replay-ratio' as string]: `${width} / ${height}` }}
      tabIndex={-1}
    >
      <div className="replay-fit" ref={measure}>
        {front === null ? (
          <p className="replay-why">{why}</p>
        ) : (
          <div
            className="replay-canvas"
            style={{ inlineSize: Math.floor(width * scale), blockSize: Math.floor(height * scale) }}
          >
            {[shown, coming].map((s) =>
              s === null ? null : (
                <iframe
                  key={s.url}
                  className={s === shown ? 'replay-sheet is-shown' : 'replay-sheet'}
                  src={s.url}
                  title={s === shown ? label : 'Page that loads'}
                  aria-hidden={s === shown ? undefined : true}
                  sandbox=""
                  referrerPolicy="no-referrer"
                  tabIndex={-1}
                  style={{
                    inlineSize: side(s.width, 1280),
                    blockSize: side(s.height, 720),
                    transform: `scale(${scale})`,
                  }}
                  onLoad={() => land(s.url)}
                />
              ),
            )}
            {point ? (
              <span
                className="replay-point"
                aria-hidden
                style={{ insetInlineStart: point.x * scale, insetBlockStart: point.y * scale }}
              />
            ) : null}
          </div>
        )}
      </div>
    </div>
  )
}
