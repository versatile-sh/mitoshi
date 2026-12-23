import { useState } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { href } from '../../app/route'
import {
  Badge,
  Banner,
  Button,
  Cell,
  Empty,
  LinkButton,
  SectionNav,
  SeverityBadge,
  Switch,
  Tip,
} from '../../ui'
import { useSave, type Saver } from '../settings/useSave'
import { refreshAlerting, useAlertEffectQuery } from './api'
import {
  categoryBlurb,
  categoryLabel,
  inCategory,
  sectionAnchor,
  sectionOptions,
  stateLabel,
  unitText,
} from './derive'
import { EffectBox } from './Preview'
import { Item, ReadOnly, Section } from './Item'
import { RuleForm } from './RuleForm'
import type { Severity } from '../../model/types'
import {
  categories,
  type AlertDetector,
  type AlertingView,
  type AlertRule,
  type Category,
  type Effect,
} from './types'
import { pendingPoll } from '../../api/api'

const severities: readonly Severity[] = ['critical', 'high', 'medium', 'low', 'info']

const asSeverity = (v: string): Severity | null => severities.find((s) => s === v) ?? null

type Shared = {
  effect: Effect | undefined
  editable: boolean
  saver: Saver
  toggle: (id: string, on: boolean) => void
}

const State = ({ id, on, shared, off }: { id: string; on: boolean; shared: Shared; off: string }) =>
  shared.editable ? (
    <Switch
      label={`${id} enabled`}
      hideLabel
      checked={on}
      onChange={(next) => !shared.saver.saving && shared.toggle(id, next)}
    />
  ) : (
    <Badge tone={on ? 'ok' : 'neutral'}>{on ? 'Active' : off}</Badge>
  )

const Facts = ({ d }: { d: AlertDetector }) => (
  <>
    {d.params.map((p, i) => (
      <span key={p.key}>
        {i > 0 ? ' · ' : ''}
        <Tip tip={p.meaning}>
          <span>
            {p.label ?? p.key} {unitText(p.value, p.unit)}
          </span>
        </Tip>
        {p.overridden ? (
          <span className="al-over"> (yours, default {unitText(p.default, p.unit)})</span>
        ) : null}
      </span>
    ))}
  </>
)

const Said = ({ id, shared }: { id: string; shared: Shared }) =>
  shared.effect && shared.effect.detectors[id] ? (
    <EffectBox effect={shared.effect} counts={shared.effect.detectors[id]} />
  ) : null

const Detectors = ({
  category,
  detectors,
  shared,
}: {
  category: Category
  detectors: AlertDetector[]
  shared: Shared
}) => (
  <Section
    id={sectionAnchor(category)}
    title={categoryLabel[category]}
    count={detectors.length}
    blurb={categoryBlurb[category]}
  >
    {detectors.map((d) => (
      <Item
        key={d.id}
        id={d.id}
        title={d.title}
        summary={d.summary}
        state={
          <>
            {d.state === 'needs_samples' ? (
              <Badge tone="warn" title={stateLabel.needs_samples.tip}>
                {stateLabel.needs_samples.text}
              </Badge>
            ) : null}
            <State id={d.id} on={d.enabled} shared={shared} off="Off" />
          </>
        }
        facts={d.params.length > 0 ? <Facts d={d} /> : null}
        actions={<Said id={d.id} shared={shared} />}
      />
    ))}
  </Section>
)

const RuleItem = ({
  r,
  shared,
  onEdit,
}: {
  r: AlertRule
  shared: Shared
  onEdit: (r: AlertRule) => void
}) => {
  const severity = asSeverity(r.severity)
  return (
    <Item
      id={r.id}
      title={r.title}
      summary={`Flags a ${r.scope} when ${r.when.length > 0 ? r.when.join(' and ') : 'it is evaluated'}.`}
      state={
        <>
          {severity ? <SeverityBadge severity={severity} /> : null}
          {r.extension ? <Badge tone="neutral">extension</Badge> : null}
          <State id={r.id} on={r.enabled} shared={shared} off="Off" />
        </>
      }
      facts={r.action ? <>Suggests: {r.action}</> : null}
      actions={
        <>
          <Said id={r.id} shared={shared} />
          {shared.editable && !r.extension && r.rule ? (
            <Button variant="ghost" onClick={() => onEdit(r)}>
              Edit
            </Button>
          ) : null}
        </>
      }
      yaml={r.yaml}
    />
  )
}

/** The rules of the person first, then the ones of extensions, the programs, and the built-in detectors by category; each says what it flags in the last runs. */
export const RulesTab = ({ view }: { view: AlertingView }) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const [open, setOpen] = useState<AlertRule | 'new' | null>(null)
  const [pending, setPending] = useState(0)
  const { data: effect } = useAlertEffectQuery(undefined, pendingPoll(pending))
  const left = effect?.pending ?? 0
  if (left !== pending) setPending(left)
  const editable = view.edit !== undefined && !view.edit.rules_reason
  const shared: Shared = {
    effect,
    editable,
    saver,
    toggle: (id, enabled) => {
      void saver.save({ detectors: { [id]: { enabled } } }).then((ok) => {
        if (ok) void refreshAlerting(dispatch)
      })
    },
  }
  const own = view.rules.filter((r) => !r.extension)
  const added = view.rules.filter((r) => r.extension)
  const options = sectionOptions(view)
  const live = view.detectors.filter((d) => d.state === 'active').length
  return (
    <Cell
      id="alerting-rules"
      size="fill"
      title="Rules"
      info="A rule or a detector reads a finished run and raises findings. A change is in force at once, also for the runs that are already here."
      meta={`${live} of ${view.detectors.length} detectors active`}
      scroll
      data={{ detectors: view.detectors, rules: view.rules, external: view.external }}
    >
      <SectionNav
        label="Rule categories"
        items={options.map((o) => ({ id: sectionAnchor(o.value), label: `${o.label} ${o.count}` }))}
      />
      <ReadOnly reason={view.edit?.rules_reason} />
      {saver.problem ? <Banner tone="danger">{saver.problem.detail || saver.problem.title}</Banner> : null}
      <div className="al-sections">
        <Section
          id={sectionAnchor('yours')}
          title="Your rules"
          count={own.length}
          actions={
            <>
              {editable ? (
                <Button variant="secondary" icon="plus" onClick={() => setOpen('new')}>
                  New rule
                </Button>
              ) : null}
              <LinkButton href={href({ name: 'settings', tab: 'detectors' })}>Tune the thresholds</LinkButton>
            </>
          }
        >
          {own.map((r) => (
            <RuleItem key={r.id} r={r} shared={shared} onEdit={setOpen} />
          ))}
          {own.length === 0 ? (
            <li>
              <Empty title="No rule of your own yet">
                A rule flags a job or a step by its name, its result, or the time and memory it takes.
              </Empty>
            </li>
          ) : null}
        </Section>
        {added.length + view.external.length > 0 ? (
          <Section
            title="From extensions and programs"
            count={added.length + view.external.length}
            blurb="Rules of an extension, and programs that read each analysed run."
          >
            {added.map((r) => (
              <RuleItem key={r.id} r={r} shared={shared} onEdit={setOpen} />
            ))}
            {view.external.map((e) => (
              <Item
                key={e.id}
                id={e.id}
                title={e.program}
                summary={`Runs ${e.program} on each analysed run.`}
                state={
                  <>
                    {e.extension ? <Badge tone="neutral">extension</Badge> : null}
                    <State id={e.id} on={e.enabled} shared={shared} off="Off" />
                  </>
                }
                actions={<Said id={e.id} shared={shared} />}
                yaml={e.yaml}
              />
            ))}
          </Section>
        ) : null}
        {categories.map((c) => {
          const detectors = inCategory(view.detectors, c)
          return detectors.length > 0 ? (
            <Detectors key={c} category={c} detectors={detectors} shared={shared} />
          ) : null
        })}
      </div>
      {open ? (
        <RuleForm
          rule={open === 'new' ? undefined : open.rule}
          taken={view.rules.map((r) => r.id)}
          onClose={() => setOpen(null)}
        />
      ) : null}
    </Cell>
  )
}
