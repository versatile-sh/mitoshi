import { isFailedItem } from '../model/conclusion'
import { runHref } from './route'

export type RunLinkSource = {
  repo: string
  id: number
  attempt: number
  status?: string | undefined
  conclusion?: string | null | undefined
}

/** The link to a run: a finished run that failed opens on its Failures tab, every other run on its summary. */
export const runLink = (r: RunLinkSource): string =>
  runHref(r, isFailedItem(r) ? { tab: 'failures' } : {})
