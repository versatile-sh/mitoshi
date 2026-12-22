import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { getPrefs, setPref } from '../../lib/prefs'
import { runName } from '../../lib/runName'
import { endLine, followKey, placeLine } from './derive'
import type { Follow } from './types'

export type BrowserNotices = 'missing' | 'blocked' | 'off' | 'on'

const known = (): boolean => typeof Notification === 'function'

/** Whether the browser can tell about a run while this page is not in front, and whether it may. */
export const browserNotices = (): BrowserNotices => {
  if (!known()) return 'missing'
  if (Notification.permission === 'denied') return 'blocked'
  return getPrefs().notices === 'browser' && Notification.permission === 'granted' ? 'on' : 'off'
}

/** Turns the notices of the browser on, asking for its permission the first time, or off. */
export const setBrowserNotices = async (on: boolean): Promise<void> => {
  if (!on || !known()) {
    setPref('notices', 'page')
    return
  }
  const may = Notification.permission === 'default' ? await Notification.requestPermission() : 'granted'
  setPref('notices', may === 'granted' ? 'browser' : 'page')
}

const inFront = (): boolean => document.visibilityState === 'visible' && document.hasFocus()

/** Shows the end of a run as a notice of the browser when the page is not in front; every open tab names the same one. */
export const tellBrowser = (f: Follow): void => {
  if (browserNotices() !== 'on' || inFront()) return
  const notice = new Notification(runName({ ...f, number: f.number || undefined }), {
    body: `${endLine(f)}\n${placeLine(f)}`,
    tag: `${followKey(f)}/${f.attempt}`,
  })
  notice.addEventListener('click', () => {
    window.focus()
    go(href({ name: 'run', repo: f.repo, id: f.id, attempt: 0 }))
    notice.close()
  })
}
