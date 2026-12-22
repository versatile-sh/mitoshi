import type { RunKey } from '../../api/api'
import { useRunInterface } from './interfaceApi'

/** The two views about the interface, as values of the sources of the Tests tab. */
export const INTERFACE = 'interface'
export const ACCESSIBILITY = 'accessibility'

type Source = { value: string; label: string }

const controls: Source = { value: INTERFACE, label: 'Interface' }
const problems: Source = { value: ACCESSIBILITY, label: 'Accessibility' }
const both = [controls, problems]
const none: Source[] = []

/** Whether a source of the Tests tab is one of the views about the interface. */
export const isSurface = (source: string | undefined): boolean =>
  source === INTERFACE || source === ACCESSIBILITY

const opensPages = (tool: string): boolean => tool === 'playwright' || tool === 'cypress'

/** The views about the interface that a run offers: both for one whose `tools` open pages, which also say how to get them, and for any other what its artifacts have. `tools` is null while nobody knows yet. */
export const useSurfaces = (run: RunKey, tools: readonly string[] | null): Source[] => {
  const browser = tools === null ? null : tools.some(opensPages)
  const { currentData } = useRunInterface(run, browser !== false)
  if (browser) return both
  if (browser === null || !currentData || currentData.sources.length === 0) return none
  return currentData.total === null ? [problems] : both
}
