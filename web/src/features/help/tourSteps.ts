import type { TourId } from './pageHelp'

export type TourStop = { target: string; title: string; text: string }

/** The tours. Stops of one tour that share a title are one stop in several forms: the first form whose target can be seen is shown. */
export const TOURS: Record<TourId, TourStop[]> = {
  home: [
    {
      target: '.ci-metrics',
      title: 'The numbers for your range',
      text: 'Runs, failure rate, median duration, queue time and cost, for the time range in the top bar. Change the range and every number follows.',
    },
    {
      target: '#home-attention',
      title: 'Start here when something broke',
      text: 'Each workflow and branch that is still failing, and for how long. A row opens its newest failed run.',
    },
    {
      target: '#home-tab-health',
      title: 'Health',
      text: 'Every repository with what is failing first. Open one for its runs, pull requests and trends.',
    },
    {
      target: '#help-button',
      title: 'Help is always here',
      text: 'This button opens the tour, the setup guide, the glossary and the guides, with an explanation of the page you are on.',
    },
    {
      target: '.topbar [aria-label="Open menu"]',
      title: 'Help is always here',
      text: 'Open the menu, tap your name and choose Documentation: the tour, the setup guide, the glossary and the guides are there.',
    },
  ],
  run: [
    {
      target: '[aria-label="Run sections"]',
      title: 'Every view of one run',
      text: 'Summary comes first. Pipeline draws the jobs as boxes or on a time axis. Jobs lists them with their steps, the shards and the workflow file. Then what failed, what to fix, the tests and the artifacts.',
    },
    {
      target: '#stat-wall',
      title: 'Wall time is not runner time',
      text: 'Wall time runs from the first start to the last end. Runner time adds every job, so it is larger when jobs run in parallel.',
    },
    {
      target: '#jobs-summary',
      title: 'Every job of the run',
      text: 'How long each one waited for a runner and how long it ran. The jobs on the critical path decide when the run ends. Open a job for its steps, resource use and logs.',
    },
    {
      target: '#top-insights',
      title: 'What to fix, worst first',
      text: 'Each row names what to fix and the time it could save. Open one for where the run is now, where it could be and what to do.',
    },
    {
      target: '#run-tab-insights',
      title: 'What to fix, worst first',
      text: 'The findings of this run, each with where it is now, where it could be and what to do.',
    },
  ],
}

/** What a stop points at; nothing when it is not on the page or takes no room there. */
export const findTarget = ({ target }: TourStop): Element | null => {
  const el = document.querySelector(target)
  return el && el.getClientRects().length > 0 ? el : null
}
