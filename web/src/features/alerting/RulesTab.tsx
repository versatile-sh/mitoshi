import { useState } from 'react'
import { Badge, Cell, Empty, Segmented, SeverityBadge, Tip } from '../../ui'
import {
  categoryBlurb,
  categoryLabel,
  filterOptions,
  inCategory,
  stateLabel,
  unitText,
  type RuleFilter,
} from './derive'
import { ConfigHint, Item, Section } from './Item'
import type { Severity } from '../../model/types'
import { categories, type AlertDetector, type AlertingView, type Category } from './types'

const severities: readonly Severity[] = ['critical', 'high', 'medium', 'low', 'info']

const asSeverity = (v: string): Severity | null => severities.find((s) => s === v) ?? null

const DetectorState = ({ d }: { d: AlertDetector }) => (
  <Tip tip={stateLabel[d.state].tip} align="end">
    <Badge tone={d.state === 'active' ? 'ok' : d.state === 'disabled' ? 'neutral' : 'warn'}>
      {stateLabel[d.state].text}
    </Badge>
  </Tip>
)

const Facts = ({ d }: { d: AlertDetector }) =>
  d.params.length === 0 ? null : (
    <>
      {d.params.map((p, i) => (
        <span key={p.key}>
          {i > 0 ? ' · ' : ''}
          <Tip tip={p.meaning}>
            <span className="mono">
              {p.key} {unitText(p.value, p.unit)}
            </span>
          </Tip>
          {p.overridden ? (
            <span className="al-over"> (yours, default {unitText(p.default, p.unit)})</span>
          ) : null}
        </span>
      ))}
    </>
  )

const Detectors = ({ category, detectors }: { category: Category; detectors: AlertDetector[] }) => (
  <Section title={categoryLabel[category]} count={detectors.length} blurb={categoryBlurb[category]}>
    {detectors.map((d) => (
      <Item
        key={d.id}
        id={d.id}
        title={d.title}
        summary={d.summary}
        state={<DetectorState d={d} />}
        facts={<Facts d={d} />}
        yaml={d.state === 'disabled' ? d.yaml : `${d.yaml}\n\n${d.disable_yaml}`}
      />
    ))}
  </Section>
)

const Yours = ({ view }: { view: AlertingView }) => (
  <>
    <Section
      title="Your rules"
      count={view.rules.length}
      blurb="Rules you wrote under rules: in the file. Each one raises a finding when its conditions hold for a step or a job."
    >
      {view.rules.map((r) => {
        const severity = asSeverity(r.severity)
        return (
          <Item
            key={r.id}
            id={r.id}
            title={r.title}
            summary={`Raises a finding on a ${r.scope} when ${r.when.length > 0 ? r.when.join(' and ') : 'it is evaluated'}.`}
            state={
              <>
                {severity ? <SeverityBadge severity={severity} /> : null}
                <Badge tone={r.enabled ? 'ok' : 'neutral'}>{r.enabled ? 'Active' : 'Disabled'}</Badge>
              </>
            }
            facts={r.action ? <>Suggests: {r.action}</> : null}
            yaml={r.yaml}
          />
        )
      })}
    </Section>
    <Section
      title="External detectors"
      count={view.external.length}
      blurb="Programs you registered under detectors:. The server runs them on each analysed run and turns their output into findings."
    >
      {view.external.map((e) => (
        <Item
          key={e.id}
          id={e.id}
          title={e.program}
          summary={`Runs ${e.program} on each analysed run.`}
          state={<Badge tone={e.enabled ? 'ok' : 'neutral'}>{e.enabled ? 'Active' : 'Disabled'}</Badge>}
          yaml={e.yaml}
        />
      ))}
    </Section>
  </>
)

const NoneYet = () => (
  <Empty title="No rule or external detector of your own is configured">
    Add one under <code>rules:</code> or <code>detectors:</code> in the file.
  </Empty>
)

/** The built-in detectors by category, then the rules and external detectors the user wrote. */
export const RulesTab = ({ view }: { view: AlertingView }) => {
  const [filter, setFilter] = useState<RuleFilter>('all')
  const options = filterOptions(view)
  const active = options.some((o) => o.value === filter) ? filter : 'all'
  const own = view.rules.length + view.external.length
  const shown: Category[] = active === 'all' ? [...categories] : active === 'yours' ? [] : [active]
  const live = view.detectors.filter((d) => d.state === 'active').length
  return (
    <Cell
      id="alerting-rules"
      size="fill"
      title="Rules"
      info="A detector reads a finished run and raises findings. Built-in detectors are grouped by what they look at; your own rules and external detectors come from the file."
      meta={`${live} of ${view.detectors.length} detectors active`}
      scroll
      data={{ detectors: view.detectors, rules: view.rules, external: view.external }}
    >
      <div className="al-filter">
        <Segmented
          label="Rule category"
          value={active}
          onChange={setFilter}
          options={options.map((o) => ({ value: o.value, label: `${o.label} ${o.count}` }))}
        />
      </div>
      <ConfigHint file={view.config_file} />
      <div className="al-sections">
        {shown.map((c) => {
          const detectors = inCategory(view.detectors, c)
          return detectors.length > 0 ? <Detectors key={c} category={c} detectors={detectors} /> : null
        })}
        {active === 'all' || active === 'yours' ? own > 0 ? <Yours view={view} /> : <NoneYet /> : null}
      </div>
    </Cell>
  )
}
