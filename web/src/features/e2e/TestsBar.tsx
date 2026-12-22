import { useState, type ReactNode } from 'react'
import { useAddressShown, type TestsFocus, type TestView } from '../../app/route'
import { Button, Icon, Menu, MenuItem, MultiSelect, Popover, SearchField, Segmented, Tip } from '../../ui'
import { facet, isFiltered, outcomeLabel } from './derive'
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

const Chips = ({ run, words, focus, onChange }: FilterProps) => {
  const have = outcomes.filter((o) => (run.totals[o] ?? 0) > 0)
  const projects = facet(run.tests.map((t) => t.project))
  const specs = facet(run.tests_cut > 0 ? run.specs.map((s) => s.path) : run.tests.map((t) => t.spec))
  const tags = facet(run.tests.flatMap((t) => t.tags))
  const set = (key: 'outcome' | 'project' | 'spec' | 'tag') => (value: string[]) =>
    onChange({ ...focus, [key]: value })
  const every = [
    { key: 'outcome', name: 'Result', options: have, shown: have.length > 1 },
    { key: 'project', name: 'Project', options: projects, shown: projects.length > 1 },
    { key: 'spec', name: capital(words.unit), options: specs, shown: specs.length > 1 },
    { key: 'tag', name: 'Tag', options: tags, shown: tags.length > 0 },
  ] as const
  const chips = every.filter((c) => c.shown)
  if (chips.length === 0) return null
  return (
    <span className="e2e-chips">
      {chips.map((c) => (
        <MultiSelect
          key={c.key}
          label={c.name}
          options={[...c.options]}
          {...(c.key === 'outcome' ? { labels: outcomeLabel } : {})}
          value={focus[c.key] ?? []}
          onChange={set(c.key)}
        />
      ))}
    </span>
  )
}

const Search = ({ focus, onChange }: Pick<FilterProps, 'focus' | 'onChange'>) => {
  const shown = useAddressShown()
  const [text, setText] = useState(focus.q ?? '')
  if (shown && (focus.q ?? '') !== text) setText(focus.q ?? '')
  return (
    <SearchField
      label="Search tests"
      placeholder="Search"
      value={text}
      onChange={(q) => {
        setText(q)
        onChange({ ...focus, q })
      }}
    />
  )
}

export type TestsBarProps = FilterProps & {
  view: TestView
  onView: (view: TestView) => void
  count: string
  menu: (close: () => void) => ReactNode
}

/** The one row over the tests of a run: the views people read, the search and the filters with what they leave, and a menu with the rest. */
export const TestsBar = ({ run, words, focus, onChange, view, onView, count, menu }: TestsBarProps) => {
  const [unfolded, setUnfolded] = useState(false)
  const views = MAIN.includes(view) ? MAIN : [...MAIN, view]
  const chosen = [focus.outcome, focus.project, focus.spec, focus.tag].filter((v) => v?.length).length
  return (
    <div
      className={unfolded ? 'e2e-filters e2e-bar is-open' : 'e2e-filters e2e-bar'}
      role="group"
      aria-label="Filters"
    >
      <span className="e2e-views">
        <Segmented<TestView>
          label="View of the tests"
          value={view}
          options={views.map((v) => ({ value: v, label: label(v, words) }))}
          onChange={onView}
        />
        <Tip tip={about(view, words)} placement="below" align="start">
          <Icon name="info" size={14} label={`About ${viewTitle(view, words)}`} />
        </Tip>
      </span>
      <Search focus={focus} onChange={onChange} />
      <span className="e2e-fold">
        <Button
          variant="secondary"
          icon="filter"
          aria-expanded={unfolded}
          onClick={() => setUnfolded(!unfolded)}
        >
          Filters{chosen > 0 ? <span className="mono muted"> {chosen}</span> : null}
        </Button>
      </span>
      {view === 'timeline' ? null : <Chips run={run} words={words} focus={focus} onChange={onChange} />}
      {isFiltered(focus) ? (
        <span className="e2e-left">
          {count ? <span className="muted">{count}</span> : null}
          <Button variant="ghost" icon="x" onClick={() => onChange(unfiltered(focus))}>
            Clear
          </Button>
        </span>
      ) : null}
      <span className="e2e-bar-end">
        <Popover
          label="More about the tests of this run"
          placement="end"
          caret={false}
          triggerClassName="is-quiet"
          trigger={<Icon name="more" size={16} />}
        >
          {(close) => (
            <Menu label="More about the tests of this run">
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
            </Menu>
          )}
        </Popover>
      </span>
    </div>
  )
}
