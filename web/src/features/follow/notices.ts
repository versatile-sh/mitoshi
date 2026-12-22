import { createExternalStore } from '../../lib/externalStore'
import { prefersReducedMotion } from '../../lib/motion'
import { isFailedConclusion } from '../../model/conclusion'
import { tellBrowser } from './browserNotice'
import { followKey } from './derive'
import type { Follow } from './types'

/** A followed run that ended, on screen until it is closed; a run that did not fail leaves by itself. */
export type Notice = { key: string; follow: Follow; leaving: boolean }

const STAY_MS = 15_000
const LEAVE_MS = 220
const MOST = 4

export const noticeStore = createExternalStore<readonly Notice[]>([])

export const dismissNotice = (key: string): void => {
  noticeStore.update((all) => all.map((n) => (n.key === key ? { ...n, leaving: true } : n)))
  setTimeout(
    () => noticeStore.update((all) => all.filter((n) => n.key !== key || !n.leaving)),
    prefersReducedMotion() ? 0 : LEAVE_MS,
  )
}

/** Says on the page, and outside it when the person asked for that, that these runs ended. */
export const announce = (ended: readonly Follow[]): void => {
  for (const follow of ended) {
    const key = `${followKey(follow)}/${follow.attempt}`
    noticeStore.update((all) =>
      [{ key, follow, leaving: false }, ...all.filter((n) => n.key !== key)].slice(0, MOST),
    )
    tellBrowser(follow)
    if (!isFailedConclusion(follow.conclusion)) setTimeout(() => dismissNotice(key), STAY_MS)
  }
}
