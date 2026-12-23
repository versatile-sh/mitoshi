import { useEffect, useState } from 'react'
import { linkTo } from '../../app/address'
import { copyText } from '../../lib/clipboard'
import { configOf } from './asConfig'
import type { HomeBoards } from './home'
import { codeOf } from './layoutCode'
import { asLinked, boardPlace, linkedOf, STANDARD } from './open'

/** What of a dashboard can be copied: a link to it, or the text that makes it the one everybody starts with. */
export type Copied = 'link' | 'configuration'

type Shown = Pick<HomeBoards, 'id' | 'name' | 'isShared' | 'shown'>

/** The place that shows somebody else what is on screen: a dashboard that everybody sees by its name, any other one with its whole layout. */
export const placeToSend = ({ id, name, isShared, shown }: Shown): string =>
  isShared || !shown
    ? boardPlace(id)
    : boardPlace(
        asLinked({ layout: codeOf(shown), name: id === STANDARD ? '' : (linkedOf(id)?.name ?? name) }),
      )

const textOf = (what: Copied, home: Shown): string => {
  if (what === 'link') return linkTo(placeToSend(home))
  return home.shown ? configOf(home.shown) : ''
}

const SAID_MS = 1600

/** Copies a link or the configuration. `copied` says for a moment which one it was, and `refused` is what the browser did not let the page copy. */
export const useCopying = () => {
  const [copied, setCopied] = useState<Copied | null>(null)
  const [refused, setRefused] = useState<{ what: Copied; text: string } | null>(null)
  useEffect(
    function takeTheWordBack() {
      if (copied === null) return undefined
      const id = window.setTimeout(() => setCopied(null), SAID_MS)
      return () => window.clearTimeout(id)
    },
    [copied],
  )
  const copy = async (what: Copied, home: Shown): Promise<void> => {
    const text = textOf(what, home)
    const isDone = await copyText(text)
    setCopied(isDone ? what : null)
    setRefused(isDone ? null : { what, text })
  }
  return { copied, refused, copy, forgetRefused: () => setRefused(null) }
}
