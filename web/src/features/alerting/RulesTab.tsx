import { useRef, useState } from 'react'
import { pendingPoll } from '../../api/api'
import { replacePlace } from '../../app/address'
import { useAppDispatch } from '../../app/hooks'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { Badge, Button, Cell, Empty, Note, SearchField, Switch, useOpenRow } from '../../ui'
import { STACKED } from '../run/Detail'
import { informsOnly } from '../settings/model'
import { useThresholdDrafts } from '../settings/thresholdDrafts'
import { useSave } from '../settings/useSave'
import { AddButton } from './AddButton'
import { refreshAlerting, useAlertEffectQuery } from './api'
import { DetectorPanel } from './DetectorPanel'
import { needsSampler } from './derive'
import { sumOf } from './effect'
import { ListRow } from './ListRow'
import { newHref, openHref, useOpenAt } from './openAt'
import { RuleFacts } from './RuleFacts'
import { entryGroups, findEntries, switchOf, YOURS, type Entry, type Turned } from './ruleList'
import { FIRST_ROW, RulePanel, useUnsavedRules } from './RulePanel'
import type { AlertingView, Counts } from './types'
import { useReason } from './useReason'

const TAB = 'rules'

const ADD = 'alerting-new-rule'

type StandingProps = { e: Entry; counts: Counts | undefined; unsaved: boolean }

const Standing = ({ e, counts, unsaved }: StandingProps) => {
  if (unsaved) return <span className="st-pending">Not saved</span>
  if (e.kind === 'detector' && e.detector.state === 'needs_samples')
    return (
      <Badge tone="warn" title={needsSampler.tip}>
        {needsSampler.text}
      </Badge>
    )
  if (e.kind === 'detector' && informsOnly(e.detector)) return 'Informs only'
  const { flagged, judged } = sumOf(counts ?? [])
  return flagged > 0 ? `${flagged} of ${plural(judged, 'run')}` : null
}

/** Opens the form of a new rule; it stands at the end of the tabs. */
export const AddRule = ({ view }: { view: AlertingView }) => (
  <AddButton
    id={ADD}
    label="New rule"
    to={newHref(TAB)}
    first={FIRST_ROW}
    open={useOpenAt().fresh}
    off={useReason(view, TAB)}
  />
)

/** Everything that raises findings in one list, each with its switch and how many of the last runs it flags; the open one stands beside the list with what can be changed of it. */
export const RulesTab = ({ view }: { view: AlertingView }) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const at = useOpenAt()
  const stacked = useMedia(STACKED)
  const reason = useReason(view, TAB)
  const [query, setQuery] = useState('')
  const [turned, setTurned] = useState<Turned | null>(null)
  const [saved, setSaved] = useState({ id: '', made: false })
  const [pending, setPending] = useState(0)
  const { data: effect } = useAlertEffectQuery(undefined, pendingPoll(pending))
  const left = effect?.pending ?? 0
  if (left !== pending) setPending(left)
  const typedRules = useUnsavedRules(view.rules)
  const numbers = useThresholdDrafts(view.detectors, saver)
  const editable = reason === ''
  const list = useRef<HTMLDivElement>(null)
  useOpenRow(list, at.id)
  const groups = entryGroups(view)
  const all = groups.flatMap((g) => g.entries)
  const shown = findEntries(groups, query)
  const picked = all.find((e) => e.id === at.id)
  const open = at.fresh ? undefined : (picked ?? all[0])
  const unsaved = (e: Entry): boolean =>
    e.kind === 'detector' ? numbers.changes([e.detector]) > 0 : typedRules.has(e.id)
  const close = () => replacePlace(href({ name: 'alerting', tab: TAB }))
  const closeToAdd = () => {
    close()
    document.getElementById(ADD)?.focus({ preventScroll: true })
  }
  const toggle = async (id: string, on: boolean) => {
    setTurned({ id, on })
    const isSaved = await saver.save({ detectors: { [id]: { enabled: on } } })
    if (isSaved) await refreshAlerting(dispatch)
    setTurned(isSaved ? null : { id, on, refused: true })
  }
  const switchAt = (e: Entry) => switchOf(e, turned, saver.problem)
  const own = open?.kind === 'rule' && open.rule.rule && !open.rule.extension ? open.rule : undefined
  const side = { picked: at.fresh || picked !== undefined, onClose: close }
  return (
    <>
      {reason ? (
        <div className="al-notes">
          <Note icon="info">{reason}</Note>
        </div>
      ) : null}
      <div className="panel-frame al-frame">
        <Cell
          id="alerting-rules"
          size="fill"
          title="What raises a finding"
          info="A rule or a detector reads a finished run and raises findings. A change is in force at once, also for the runs that are already here."
          meta={`${all.filter((e) => switchAt(e).on).length} of ${all.length} on`}
          data={{ detectors: view.detectors, rules: view.rules, external: view.external }}
        >
          <div className="al-list" ref={list}>
            <div className="al-find">
              <SearchField label="Find a rule" placeholder="Find a rule" value={query} onChange={setQuery} />
            </div>
            {shown.map((g) => (
              <section key={g.title} aria-label={g.title}>
                <h3 className="al-group">{g.title}</h3>
                {g.title === YOURS && g.entries.length === 0 ? (
                  <p className="al-hint">
                    None yet. A rule of your own flags a job or a step by its name, its result, or the time
                    and memory it takes.
                  </p>
                ) : (
                  <ul className="al-rows">
                    {g.entries.map((e) => {
                      const { on, refusal } = switchAt(e)
                      return (
                        <ListRow
                          key={e.id}
                          to={openHref(TAB, e.id)}
                          open={e === (stacked ? picked : open)}
                          off={!on}
                          name={e.title}
                          code={e.id}
                          sub={
                            refusal ? (
                              <span className="field-error" role="alert">
                                {refusal}
                              </span>
                            ) : null
                          }
                          end={<Standing e={e} counts={effect?.detectors[e.id]} unsaved={unsaved(e)} />}
                          control={
                            <Switch
                              label={`${e.title} on`}
                              hideLabel
                              checked={on}
                              disabled={!editable || saver.saving}
                              onChange={(next) => void toggle(e.id, next)}
                            />
                          }
                        />
                      )
                    })}
                  </ul>
                )}
              </section>
            ))}
            {shown.length === 0 ? (
              <Empty title="No rule matches">
                <Button variant="secondary" onClick={() => setQuery('')}>
                  Show all
                </Button>
              </Empty>
            ) : null}
          </div>
        </Cell>
        {at.fresh || (editable && own) ? (
          <RulePanel
            key={open?.id ?? 'new'}
            rule={own}
            taken={view.rules.map((r) => r.id)}
            locked={reason}
            saved={saved.id !== open?.id ? undefined : saved.made ? 'made' : 'changed'}
            asked={at.fresh}
            onSaved={(id) => {
              setSaved({ id, made: at.fresh })
              replacePlace(openHref(TAB, id))
            }}
            onRemoved={closeToAdd}
            {...side}
            onClose={at.fresh ? closeToAdd : close}
          />
        ) : open?.kind === 'detector' ? (
          <DetectorPanel key={open.id} d={open.detector} editable={editable} {...side} />
        ) : open ? (
          <RuleFacts key={open.id} entry={open} {...side} />
        ) : null}
      </div>
    </>
  )
}
