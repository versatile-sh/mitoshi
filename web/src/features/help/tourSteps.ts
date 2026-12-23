import type { TourId } from './pageHelp'

export type TourStop = { selectors: string[]; title: string; text: string }

export const TOURS: Record<TourId, TourStop[]> = {
  home: [
    {
      selectors: ['.tiles', '#tile-runs'],
      title: 'The numbers for your range',
      text: 'Runs, failure rate, median duration, queue time and cost, for the time range in the top bar. Change the range and every number follows.',
    },
    {
      selectors: ['#home-attention'],
      title: 'Start here when something broke',
      text: 'Each workflow and branch that is still failing, and for how long. Open a row to land on that run with its findings.',
    },
    {
      selectors: ['#home-health'],
      title: 'Your repositories',
      text: 'The ones that need a look, what is failing first. Open one for its runs, pull requests and trends.',
    },
    {
      selectors: ['#help-button'],
      title: 'Help is always here',
      text: 'This button reopens the tour, the setup guide, the glossary and the guides, with an explanation of the page you are on.',
    },
  ],
  run: [
    {
      selectors: ['[aria-label="Run sections"]'],
      title: 'Every view of one run',
      text: 'Summary first. Pipeline draws the jobs as a canvas or on a time axis; Jobs holds the list with its steps, the shards and the workflow file. Then what failed, what to fix, the tests and the artifacts.',
    },
    {
      selectors: ['#stat-wall'],
      title: 'Wall time is not runner time',
      text: 'Wall time runs from the first start to the last end. Runner time adds every job, so it is larger when jobs run in parallel.',
    },
    {
      selectors: ['#jobs-summary'],
      title: 'Every job, and how it moved',
      text: 'Each job with its duration and whether it got better or worse against earlier runs. Open one for its steps, resource use and logs.',
    },
    {
      selectors: ['#top-insights', '#run-tab-insights'],
      title: 'What to fix, worst first',
      text: 'Each insight says where the run is now, where it could be and the action to take. The Insights tab lists them all.',
    },
  ],
}

export const findTarget = (stop: TourStop): Element | null => {
  for (const selector of stop.selectors) {
    const el = document.querySelector(selector)
    if (el) return el
  }
  return null
}
