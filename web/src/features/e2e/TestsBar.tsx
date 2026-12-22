import type { ReactNode } from 'react'
import type { TestsFocus, TestView } from '../../app/route'
import { MenuItem } from '../../ui'
import { facet, isFiltered, outcomeLabel } from './derive'
import { ListBar, type ListFilter } from './ListBar'
import { capital, unitsText } from './stacks'
import { outcomes, type E2ERun, type Framework } from './types'

/** What the tools of a list call the file, package or class that holds their tests. */
export type Words = { unit: string; units: string; tools: readonly Framework[] }

const label = (view: TestView, { units }: Words): string =>
  ({
    causes: 'What broke',
    compare: 'Changes',
    specs: capital(units),
    tests: 'All tests',
    timeline: 'Machines',
  })[view]

/** What a view of the tests is, for a reader who does not see the switch. */
export const viewTitle = (view: TestView, { units }: Words): string =>
  ({
    causes: 'What broke',
    compare: 'Changes against the base',
    specs: `Tests by ${units}`,
    tests: 'All tests',
    timeline: 'Work by machine',
  })[view]

const about = (view: TestView, { unit, units, tools }: Words): string =>
  ({
    causes:
      'Failed attempts with the same error are one cause, with every test it broke under it. New means the newest earlier result on the base branch passed; known means it already failed there.',
    compare:
      'What this run did to the tests against its base: the newest earlier run of the same workflow with test reports on the branch the pull request goes into, or on the default branch. The states of the failures come from the same results, so they are the ones of the other views.',
    specs: `${tools.length > 1 && units === 'groups' ? `The ${unitsText(tools)} of the tools of this run` : `The ${units} of this run`} with the results of their tests, worst first. Open one to see its tests.`,
    tests: 'Every test of this run, worst result first and then the slowest.',
    timeline: `One lane per worker of each machine. A bar is one attempt, or one ${unit} when the report times ${units} only. The hatched part is time the worker had nothing to run; outside of it the machine had not started or was done. An even split is what each machine would take if all had the same work. Work that names an earlier attempt of the run was done in that attempt and is drawn from its start.`,
  })[view]

const MAIN: readonly TestView[] = ['causes', 'compare', 'specs', 'tests']
const MORE = 'More about the tests of this run'

/** The focus without its filters: the tool and the view stay. */
export const unfiltered = (f: TestsFocus): TestsFocus => ({
  ...(f.tool ? { tool: f.tool } : {}),
  ...(f.view ? { view: f.view } : {}),
})

type FilterProps = {
  run: E2ERun
  words: Words
  focus: TestsFocus
  onChange: (next: TestsFocus) => void
}

const filtersOf = ({ run, words, focus, onChange }: FilterProps): ListFilter[] => {
  const have = outcomes.filter((o) => (run.totals[o] ?? 0) > 0)
  const projects = facet(run.tests.map((t) => t.project))
  const specs = facet(run.tests_cut > 0 ? run.specs.map((s) => s.path) : run.tests.map((t) => t.spec))
  const tags = facet(run.tests.flatMap((t) => t.tags))
  const every = [
    { key: 'outcome', name: 'Result', options: have, shown: have.length > 1, labels: outcomeLabel },
    { key: 'project', name: 'Project', options: projects, shown: projects.length > 1 },
    { key: 'spec', name: capital(words.unit), options: specs, shown: specs.length > 1 },
    { key: 'tag', name: 'Tag', options: tags, shown: tags.length > 0 },
  ] as const
  return every
    .filter((f) => f.shown)
    .map(({ key, name, options, ...f }) => ({
      name,
      options,
      labels: 'labels' in f ? f.labels : undefined,
      value: focus[key],
      onChange: (value) => onChange({ ...focus, [key]: value }),
    }))
}

export type TestsBarProps = FilterProps & {
  view: TestView
  onView: (view: TestView) => void
  count: string
  menu: (close: () => void) => ReactNode
}

/** The one row over the tests of a run: the views people read, the search and the filters with what they leave, and a menu with the rest. */
export const TestsBar = ({ view, onView, count, menu, ...filter }: TestsBarProps) => {
  const { words, focus, onChange } = filter
  const views = MAIN.includes(view) ? MAIN : [...MAIN, view]
  return (
    <ListBar<TestView>
      switcher={{
        label: 'View of the tests',
        value: view,
        options: views.map((v) => ({ value: v, label: label(v, words) })),
        onChange: onView,
        title: viewTitle(view, words),
        about: about(view, words),
      }}
      search={{ label: 'Search tests', q: focus.q, onSearch: (q) => onChange({ ...focus, q }) }}
      filters={view === 'timeline' ? [] : filtersOf(filter)}
      left={count}
      onClear={isFiltered(focus) ? () => onChange(unfiltered(focus)) : null}
      more={MORE}
      menu={(close) => (
        <>
          <MenuItem
            icon="clock"
            active={view === 'timeline'}
            onSelect={() => {
              close()
              onView('timeline')
            }}
          >
            Work by machine
          </MenuItem>
          {menu(close)}
        </>
      )}
    />
  )
}
