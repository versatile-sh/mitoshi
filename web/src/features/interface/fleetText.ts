import type { InterfaceTab } from '../../app/route'
import { count, plural } from '../../lib/format'
import type { FleetInterface } from './types'

/** A list of the page about the interface: every section but the overview. */
export type InterfaceList = Exclude<InterfaceTab, 'overview'>

/** What each list has in it and in which order. */
export const aboutList: Record<InterfaceList, { label: string; about: string }> = {
  workflows: {
    label: 'Newest run of each workflow',
    about:
      'The newest run of each workflow on the default branch that says something about the interface. The smallest share of controls in use is first, and a row opens the run.',
  },
  views: {
    label: 'Views that the tests opened',
    about:
      'The views in the newest run of each workflow, the smallest share of used controls first. A row opens the map of the view.',
  },
  accessibility: {
    label: 'Recurring accessibility problems',
    about:
      'Accessibility rules by the number of runs in which they found something. A row opens the rule with the elements that have the problem.',
  },
}

/** How many rows a list has on the server, which sends the first ones of a very long list. */
export const sizeOf: Record<InterfaceList, (data: FleetInterface) => number> = {
  workflows: (d) => d.repos.length,
  views: (d) => d.counts.views,
  accessibility: (d) => d.counts.rules,
}

/** A window in which the tabs of the page need the whole row, so that the chart says from how many runs it was drawn. */
export const PHONE = '(max-width: 40rem)'

/** What the numbers of the page were read from, in short, with what is missing in them for a tooltip. */
export const coverageOf = (data: FleetInterface): { text: string; short: string; tip: string } => ({
  text: [
    `${plural(data.runs, 'run')} of ${plural(data.repos.length, 'workflow')}`,
    data.runs_partial > 0 ? `${count(data.runs_partial)} partial` : '',
  ]
    .filter(Boolean)
    .join(', '),
  short: plural(data.runs, 'run'),
  tip: [
    'Runs on the default branch that left something about the interface.',
    data.runs_partial > 0
      ? 'A partial run lacks a machine or an artifact, or has failed tests, so it may have used more controls than it says.'
      : '',
    data.truncated ? 'Older runs of the time range are left out.' : '',
  ]
    .filter(Boolean)
    .join(' '),
})
