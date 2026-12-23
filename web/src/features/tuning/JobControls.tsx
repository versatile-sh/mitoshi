import { duration } from '../../lib/format'
import { Button, Icon, Menu, MenuItem, Popover, SelectField, Switch } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { kindColor, kindName, stepName } from './report'
import { machineCounts, withEdit, withoutEdit, type Edit, type Idea, type ModelJob } from './whatif'

export type Changes = {
  edits: Edit[]
  offers: (edits: Edit[]) => boolean
  change: (edits: Edit[]) => void
}

const rate = (micros: number): string => `$${(micros / 1_000_000).toFixed(3)} a minute`

const set = (c: Changes, e: Edit, on: boolean): Edit[] =>
  on ? withEdit(c.edits, e) : withoutEdit(c.edits, e)

const Machines = ({ job, ideas, c }: { job: ModelJob; ideas: Idea[]; c: Changes }) => {
  const mine = c.edits.find((e) => e.kind === 'shards' && e.job === job.id)
  const value = mine?.kind === 'shards' ? mine.n : job.machines
  const asked = ideas.filter((i) => i.kind === 'shards' && i.job === job.id).map((i) => i.n)
  const next = (n: number): Edit[] => set(c, { kind: 'shards', job: job.id, n }, n !== job.machines)
  const counts = job.shardable
    ? machineCounts(job.machines, [...asked, value]).filter((n) => n === value || c.offers(next(n)))
    : [job.machines]
  return (
    <SelectField
      label="Machines"
      value={String(value)}
      disabled={counts.length < 2}
      options={counts.map((n) => ({
        value: String(n),
        label: n === job.machines ? `${n} (today)` : String(n),
      }))}
      onChange={(v) => c.change(next(Number(v)))}
      hint={
        job.shardable
          ? 'Its tests are spread over this many, as evenly as they are today.'
          : 'It has no tests to spread, or its machines do not share one list of tests.'
      }
    />
  )
}

const Runner = ({ job, c }: { job: ModelJob; c: Changes }) => {
  const mine = c.edits.find((e) => e.kind === 'runner' && e.job === job.id)
  const value = mine?.kind === 'runner' ? mine.arg : job.class
  const next = (to: string): Edit[] => set(c, { kind: 'runner', job: job.id, arg: to }, to !== job.class)
  const sizes = job.runners.filter(
    (r) => r.class === value || r.class === job.class || c.offers(next(r.class)),
  )
  const known = sizes.some((r) => r.class === value)
  return (
    <SelectField
      label="Runner"
      value={value}
      disabled={sizes.length < 2}
      options={[
        ...(known ? [] : [{ value, label: value || 'Unknown' }]),
        ...sizes.map((r) => ({
          value: r.class,
          label: `${r.class}${r.class === job.class ? ' (today)' : ''}: ${r.cores} cores, ${r.memGb} GB, ${rate(r.rateMicros)}`,
        })),
      ]}
      onChange={(v) => c.change(next(v))}
      hint={job.runners.length > 0 ? undefined : 'Sizes are known for the runners of GitHub only.'}
    />
  )
}

const Inside = ({ job, jobs, c }: { job: ModelJob; jobs: ModelJob[]; c: Changes }) => {
  const mine = c.edits.find((e) => e.kind === 'merge' && e.job === job.id)
  const value = mine?.kind === 'merge' ? mine.arg : ''
  const next = (into: string): Edit[] => set(c, { kind: 'merge', job: job.id, arg: into }, into !== '')
  const others = jobs.filter(
    (o) =>
      o.id !== job.id &&
      job.machines === 1 &&
      o.machines === 1 &&
      o.class === job.class &&
      (o.id === value || c.offers(next(o.id))),
  )
  return others.length > 0 ? (
    <SelectField
      label="Runs in"
      value={value}
      options={[
        { value: '', label: 'A job of its own (today)' },
        ...others.map((o) => ({ value: o.id, label: `The job ${o.name}` })),
      ]}
      onChange={(v) => c.change(next(v))}
      hint="One checkout, setup and install for both."
    />
  ) : null
}

const Toggle = ({ label, edit, off, c }: { label: string; edit: Edit; off: boolean; c: Changes }) => {
  const on = withoutEdit(c.edits, edit).length < c.edits.length
  const next = set(c, edit, !on)
  return c.offers(next) ? (
    <Switch label={label} checked={off ? !on : on} onChange={() => c.change(next)} />
  ) : (
    <p className="wi-fixed">{label}</p>
  )
}

const StepMenu = ({ job, step, c }: { job: ModelJob; step: string; c: Changes }) => {
  const drop: Edit = { kind: 'drop', job: job.id, arg: step }
  const split: Edit = { kind: 'split', job: job.id, arg: step }
  const actions = [
    { text: 'Remove this step', to: withEdit(c.edits, drop) },
    ...(job.machines === 1 ? [{ text: 'Run it in a job of its own', to: withEdit(c.edits, split) }] : []),
  ].filter((a) => c.offers(a.to))
  if (actions.length === 0) return <span />
  return (
    <Popover
      label={`Change the step ${stepName(step)}`}
      trigger={<Icon name="more" />}
      triggerClassName="btn btn-ghost btn-icon"
      placement="end"
      caret={false}
    >
      {(close) => (
        <Menu label={`Change the step ${stepName(step)}`}>
          {actions.map((a) => (
            <MenuItem
              key={a.text}
              onSelect={() => {
                close()
                c.change(a.to)
              }}
            >
              {a.text}
            </MenuItem>
          ))}
        </Menu>
      )}
    </Popover>
  )
}

const Steps = ({ job, c }: { job: ModelJob; c: Changes }) => {
  const longest = Math.max(1, ...job.steps.map((s) => s.s))
  return (
    <section className="wi-part" aria-labelledby="wi-steps">
      <h4 id="wi-steps">Steps</h4>
      <ul className="wi-steps">
        {job.steps.map((s) => {
          const done = c.edits.find(
            (e) => (e.kind === 'drop' || e.kind === 'split') && e.job === job.id && e.arg === s.name,
          )
          const back = done ? withoutEdit(c.edits, done) : []
          return (
            <li key={s.name} className={done ? 'is-changed' : undefined}>
              <span className="wi-step">
                <ClipText tip={s.kind === 'other' ? s.name : `${s.name}, ${kindName[s.kind].toLowerCase()}`}>
                  {stepName(s.name)}
                </ClipText>
                <span className="wi-size" aria-hidden>
                  <span style={{ ['--w' as string]: s.s / longest, ['--c' as string]: kindColor(s.kind) }} />
                </span>
              </span>
              <span className="mono wi-took">
                {done ? (done.kind === 'drop' ? 'Removed' : 'Own job') : duration(s.s)}
              </span>
              {done ? (
                <Button
                  variant="ghost"
                  icon="x"
                  aria-label={`Put the step ${stepName(s.name)} back`}
                  disabled={!c.offers(back)}
                  onClick={() => c.change(back)}
                />
              ) : (
                <StepMenu job={job} step={s.name} c={c} />
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}

/** What can be tried on one job: its machines and runner, its cache, what it waits for and its steps. */
export const JobControls = ({
  job,
  jobs,
  ideas,
  changes: c,
}: {
  job: ModelJob
  jobs: ModelJob[]
  ideas: Idea[]
  changes: Changes
}) => (
  <>
    <Machines job={job} ideas={ideas} c={c} />
    <Runner job={job} c={c} />
    <Inside job={job} jobs={jobs} c={c} />
    {job.needs.length > 0 ? (
      <section className="wi-part" aria-labelledby="wi-needs">
        <h4 id="wi-needs">Waits for</h4>
        {job.needs.map((n) => (
          <Toggle key={n} label={n} edit={{ kind: 'undep', job: job.id, arg: n }} off c={c} />
        ))}
        {job.guessed ? (
          <p className="pf-note">
            Read from the times of the runs: the workflow file could not be read, so check it there.
          </p>
        ) : null}
      </section>
    ) : null}
    <section className="wi-part" aria-labelledby="wi-cache">
      <h4 id="wi-cache">Cache</h4>
      {job.cacheGainS > 0 ? (
        <Toggle
          label={`Hits every time, ${duration(job.cacheGainS)} less on each machine`}
          edit={{ kind: 'cache', job: job.id }}
          off={false}
          c={c}
        />
      ) : (
        <p className="pf-note">Its runs do not show how long it takes with and without a cache.</p>
      )}
    </section>
    <Steps job={job} c={c} />
  </>
)
