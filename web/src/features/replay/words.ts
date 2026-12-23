import { count as countText } from '../../lib/format'
import type { ReplayPart } from './types'

const PLAYWRIGHT = 'playwright'

const partName: Record<ReplayPart, string> = {
  steps: 'steps',
  pages: 'pages',
  frames: 'pictures of the screen',
  console: 'console messages',
  requests: 'requests',
  source: 'source files',
}

const traceOption: Partial<Record<ReplayPart, string>> = {
  pages: 'snapshots',
  frames: 'screenshots',
  source: 'sources',
}

/** Why a part is not there, and the option of the tool that adds it. */
export const lackText = (part: ReplayPart, tool: string): string => {
  const option = tool === PLAYWRIGHT ? traceOption[part] : undefined
  const lead = `This recording has no ${partName[part]}.`
  return option ? `${lead} Set ${option}: true for the trace in the configuration of Playwright.` : lead
}

/** Says that a part holds only its first `count` items. */
export const cutText = (part: ReplayPart, count: number): string =>
  `Only the first ${countText(count)} ${partName[part]} are here: the recording holds more.`

const lead: Record<string, string> = {
  expired: 'GitHub has deleted this recording',
  missing: 'This recording is not in the artifacts of the run',
  disabled: 'This server does not serve recordings',
  too_large: 'This recording is too large to open here',
  unsupported: 'This recording cannot be read here',
  damaged: 'This recording is damaged',
  not_found: 'There is no recording here',
}

const help: Record<string, string> = {
  expired: 'Raise retention-days on the upload step to keep it longer.',
  disabled: 'An admin turns them on with tests.media in the settings of the server.',
  too_large: 'Download it and open it on your machine.',
  unsupported: 'Download it and open it on your machine.',
  damaged: 'The upload of its job may have ended early.',
  not_found: 'The artifact may have been deleted, or the link is old.',
}

const sentence = (text: string): string => {
  const t = text.trim()
  return t ? `${t.charAt(0).toUpperCase()}${t.slice(1)}${/[.!?]$/.test(t) ? '' : '.'}` : ''
}

/** The title and the text for a recording that will not open however often it is asked; null for a failure that a new try may mend. */
export const closedText = (code: string, detail: string): { title: string; text: string } | null => {
  const title = Object.hasOwn(lead, code) ? lead[code] : undefined
  if (!title) return null
  const said = code === 'unsupported' || code === 'damaged' ? sentence(detail) : ''
  return { title, text: [said, help[code] ?? ''].filter(Boolean).join(' ') }
}

/** True for a recording that a person can still open on their own machine after a download. */
export const opensElsewhere = (code: string): boolean =>
  code === 'too_large' || code === 'unsupported' || code === 'damaged'
