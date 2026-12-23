import type { TourId } from './pageHelp'

/** One stop. What it points at may stand in a `tab` of the page, which the tour then opens, and `when` names what the page has to show for the stop to be told at all. */
export type TourStop = { target: string; title: string; text: string; tab?: string; when?: string }

/** The tours. Stops of one tour that share a title are one stop in several forms: the first form whose target can be seen is shown. */
export const TOURS: Record<TourId, TourStop[]> = {
  home: [
    {
      target: '.ci-metrics',
      tab: 'overview',
      title: 'The numbers for your range',
      text: 'Runs, failure rate, usual duration, waiting time and cost, for the time range in the top bar. Change the range and every number follows.',
    },
    {
      target: '#home-attention',
      tab: 'overview',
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
      text: 'A failed run opens on Failures, any other on Summary. Pipeline draws the jobs as boxes or on a time axis. Jobs lists them with their steps, the jobs split into parts and the workflow file. Then what to fix, the tests and the artifacts.',
    },
    {
      target: '#failures',
      tab: 'failures',
      when: '#run-tab-failures .tab-count',
      title: 'What broke the build',
      text: 'Each cause once, the one to start with first, and the jobs it stopped. An open one says what happened and what to do, with the line of the log where it broke.',
    },
    {
      target: '#stat-wall',
      tab: 'summary',
      title: 'Duration is not machine time',
      text: 'Duration is how long somebody waited for the run. Machine time adds every job, so it is larger when jobs run side by side, and it is what a bill counts.',
    },
    {
      target: '#longest-path',
      tab: 'summary',
      title: 'What took the time',
      text: 'The jobs that ran one after the other until the run ended, each with its wait for a machine and its longest step. Make one of them shorter and the run ends sooner. Open a job for its steps, resource use and logs.',
    },
    {
      target: '#top-insights',
      tab: 'summary',
      title: 'What to fix, worst first',
      text: 'What broke the run, then what would make it faster or cheaper, with the time it could save. Open a row for what happened and what to do.',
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
