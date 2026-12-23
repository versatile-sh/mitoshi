import { useLayoutEffect, useState } from 'react'
import { forgetSize, takeSize } from '../../lib/hold'
import { useMedia } from '../../lib/media'
import { capped } from '../../ui'

/** The first rows of a list that fit in `room` lines and how many are left: when not all fit, the last line is for telling how many. */
export const fitRows = <T>(items: readonly T[], room: number): { rows: T[]; hidden: number } =>
  capped(items, items.length <= room ? items.length : Math.max(1, room - 1))

const FEW = 6

/** Whether a list is so short that it stands over the charts of its tab in the whole width: beside them it would leave its column empty. */
export const isShort = (rows: number): boolean => rows <= FEW

const roomIn = (list: HTMLElement): number | null => {
  const body = list.closest<HTMLElement>('.cell-body')
  const row = list.querySelector<HTMLElement>('tbody > tr')
  if (!body || !row || row.offsetHeight === 0) return null
  const above = row.getBoundingClientRect().top - body.getBoundingClientRect().top + body.scrollTop
  const end = Number.parseFloat(getComputedStyle(body).paddingBlockEnd) || 0
  return Math.max(1, Math.floor((body.clientHeight - above - end) / row.offsetHeight))
}

/** How many lines of a table its panel has room for, measured again when the panel changes. It is `usual` until then, and where the panel grows with its list. */
export const useRowRoom = (usual: number): [number, (list: HTMLElement | null) => void] => {
  const framed = useMedia('(min-width: 64rem)')
  const [list, setList] = useState<HTMLElement | null>(null)
  const [room, setRoom] = useState<number | null>(null)
  useLayoutEffect(
    function measureThePanel() {
      const body = list?.closest('.cell-body')
      if (!framed || !list || !body) return undefined
      const read = (): void => setRoom(roomIn(list))
      read()
      const watch = new ResizeObserver(() => takeSize(watch, read))
      watch.observe(body)
      return () => {
        watch.disconnect()
        forgetSize(watch)
      }
    },
    [framed, list],
  )
  return [framed ? (room ?? usual) : usual, setList]
}
