import type { ReactNode } from 'react'
import { SeverityBadge } from '../../ui'
import type { Severity } from '../../model/types'
import { Fact } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import { AsYaml } from './AsYaml'
import { FromExtension } from './FromExtension'
import { ruleConditions, severities } from './rule'
import type { Entry } from './ruleList'
import { Side } from './Side'
import { FlaggedRuns, TriedBand } from './TriedRuns'
import type { AlertExternal, AlertRule } from './types'
import { useTried } from './useTried'

const isSeverity = (v: string): v is Severity => severities.some((s) => s === v)

const Conditions = ({ r }: { r: AlertRule }) => (
  <Group title="When it is raised" note={`For a ${r.scope} of which all of this holds.`}>
    {r.rule
      ? ruleConditions(r.rule).map((c) => (
          <Fact key={c.label} label={c.label}>
            {c.code ? <span className="mono">{c.value}</span> : c.value}
          </Fact>
        ))
      : r.when.map((text) => (
          <p key={text} className="st-row mono">
            {text}
          </p>
        ))}
  </Group>
)

const RuleRows = ({ r }: { r: AlertRule }) => (
  <>
    <Group title="The finding">
      <Fact label="Severity">
        {isSeverity(r.severity) ? <SeverityBadge severity={r.severity} /> : r.severity}
      </Fact>
      {r.action ? <Fact label="What to do about it">{r.action}</Fact> : null}
      {r.extension ? (
        <Fact label="Brought by">
          <FromExtension name={r.extension} />
        </Fact>
      ) : null}
    </Group>
    <Conditions r={r} />
  </>
)

const ProgramRows = ({ e }: { e: AlertExternal }) => (
  <Group title="What it is">
    <Fact label="Program" help="Reads each run after the analysis and raises findings of its own.">
      <span className="mono">{e.program}</span>
    </Fact>
    {e.extension ? (
      <Fact label="Brought by">
        <FromExtension name={e.extension} />
      </Fact>
    ) : null}
  </Group>
)

export type RuleFactsProps = {
  entry: Extract<Entry, { kind: 'rule' | 'program' }>
  picked: boolean
  onClose: () => void
}

/** A rule in words, for a person who cannot change it, or for one that an extension or a program brings. */
export const RuleFacts = ({ entry, picked, onClose }: RuleFactsProps): ReactNode => {
  const trying = useTried(entry.id, null)
  const unasked = entry.kind === 'program' && trying.tried.counts.every((n) => n === null)
  const yaml = entry.kind === 'rule' ? entry.rule.yaml : entry.program.yaml
  const brought = entry.kind === 'rule' ? entry.rule.extension : entry.program.extension
  return (
    <Side
      title={entry.title}
      sub={<span className="mono">{entry.id}</span>}
      picked={picked}
      onClose={onClose}
      foot={
        <TriedBand
          {...trying}
          tried={
            unasked ? { ...trying.tried, text: 'It reads new runs only, never an earlier one' } : trying.tried
          }
        />
      }
    >
      {entry.kind === 'rule' ? <RuleRows r={entry.rule} /> : <ProgramRows e={entry.program} />}
      <FlaggedRuns tried={trying.tried} />
      {yaml && !brought ? (
        <Group title="This rule">
          <AsYaml code={yaml} label={`${entry.id} as YAML`} />
        </Group>
      ) : null}
    </Side>
  )
}
