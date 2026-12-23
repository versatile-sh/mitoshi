import type { SpeedList } from '../../app/route'

type About = { label: string; about: string; none: string }

/** What each list of the speed of the tests is called and holds, and what it says when it holds nothing. */
export const aboutSpeed: Record<SpeedList, About> = {
  slowest: {
    label: 'Slowest',
    about: 'The tests that take longest, by the time that the slowest 5% of their runs reach.',
    none: 'No test has a time yet',
  },
  variable: {
    label: 'Vary most',
    about: 'The tests whose time changes most from run to run, among those seen in three runs or more.',
    none: 'No test varies',
  },
  regressions: {
    label: 'Got slower',
    about:
      'The tests whose newest run took at least half as long again as the runs before, the most time first.',
    none: 'No test got slower',
  },
  failing: {
    label: 'Fail most',
    about: 'The tests that failed in these runs, the most failures first.',
    none: 'No test failed',
  },
  packages: {
    label: 'Packages',
    about: 'The packages by their part of the time of all tests in these runs.',
    none: 'No package has a time yet',
  },
}
