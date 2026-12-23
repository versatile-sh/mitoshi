import { createExternalStore } from '../../lib/externalStore'
import { prefersReducedMotion } from '../../lib/motion'
import { isFailedConclusion } from '../../model/conclusion'
import { tellBrowser } from './browserNotice'
import { followKey } from './derive'
import type { Follow } from './types'

/** What the server did not do, and why. */
export type Refusal = { what: string; why: string }

/** A followed run that ended, or what was refused about one, on screen until it is closed; only a run that failed waits for that. */
export type Notice = { key: string; follow: Follow; leaving: boolean; refusal?: Refusal }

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

const show = (notice: Notice, stays: boolean): void => {
  noticeStore.update((all) => [notice, ...all.filter((n) => n.key !== notice.key)].slice(0, MOST))
  if (!stays) setTimeout(() => dismissNotice(notice.key), STAY_MS)
}

/** Says on the page, and outside it when the person asked for that, that these runs ended. */
export const announce = (ended: readonly Follow[]): void => {
  for (const follow of ended) {
    const key = `${followKey(follow)}/${follow.attempt}`
    show({ key, follow, leaving: false }, isFailedConclusion(follow.conclusion))
    tellBrowser(follow)
  }
}

/** Says on the page what the server refused about a run and why. */
export const announceRefusal = (follow: Follow, refusal: Refusal): void =>
  show({ key: `${followKey(follow)}/refused`, follow, leaving: false, refusal }, false)
