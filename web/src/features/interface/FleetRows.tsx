import { href, runHref, type InterfaceTab } from '../../app/route'
import { count, plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { RelativeTime, ShareBar, Table, Td, Th } from '../../ui'
import '../e2e/e2e.css'
import { Marked, Missing, RowGo, RowName, usePaged } from '../e2e/parts'
import { NameHead, Ranked, RepoCell, RepoHead, type HeadNote } from '../e2e/StatRows'
import { shareOf, shareText, sumOf, viewTitle } from './derive'
import { keyOf, moveOfRepo, ruleKey, viewKey, workflowName } from './fleet'
import { SeverityMark, tipOf, ViewAddress } from './parts'
import { ACCESSIBILITY, INTERFACE } from './sources'
import type { Count, FleetRepo, FleetRule, FleetView } from './types'

const REST = 'Save the list as CSV to see all of it.'

type ListProps<T> = { rows: readonly T[]; label: string; fleet: boolean; note?: HeadNote; total?: number }

type OpeningProps<T> = ListProps<T> & { to: (row: T) => string; open?: string | undefined }

const inRepo = (tab: InterfaceTab, repo: string): string => href({ name: 'interface', only: repo, tab })

const usedOf = (c: Count): string => `${count(c.used)} of ${count(c.controls)}`

const Used = ({ of }: { of: Count }) => (
  <span className="e2e-share">
    <ShareBar value={shareOf(of) ?? 0} text={usedOf(of)} />
  </span>
)

const UsedHead = ({ tip }: { tip: string }) => (
  <Th num className="e2e-w-failed" tip={tip}>
    <Ranked up>In use</Ranked>
  </Th>
)

/** The views that tests opened, the smallest share of used controls first; a row opens the map of the view. */
export const ViewRows = ({ rows, label, fleet, note, total, to, open }: OpeningProps<FleetView>) => {
  const { shown, more } = usePaged(rows, REST, total)
  return (
    <>
      <Table className={`ln-table e2e-table is-opening${fleet ? ' e2e-lines' : ''}`} label={label} sticky>
        <thead>
          <tr>
            <NameHead note={note}>View</NameHead>
            {fleet ? <RepoHead /> : null}
            <UsedHead tip="How many of the controls on this view at least one test used, of those that the tests had in front of them." />
          </tr>
        </thead>
        <tbody>
          {shown.map((v) => (
            <tr key={viewKey(v)} className={viewKey(v) === open ? 'is-open' : undefined}>
              <Td label="View">
                <RowName
                  to={to(v)}
                  {...(fleet ? { repo: v.repo } : { trail: v.view })}
                  sub={<ViewAddress view={v.view} />}
                  tip={tipOf(
                    v.view,
                    `${workflowName(v, true)} · ${usedOf(v)} controls in use, ${shareText(shareOf(v))}`,
                  )}
                >
                  {viewTitle(v.view)}
                </RowName>
                <RowGo />
              </Td>
              {fleet ? <RepoCell repo={v.repo} to={inRepo('views', v.repo)} /> : null}
              <Td label="In use" className="col-num mono">
                <Used of={v} />
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {more}
    </>
  )
}

/** The accessibility rules that found something, those of the most runs first; a row opens the rule. */
export const RuleRows = ({ rows, label, fleet, note, total, to, open }: OpeningProps<FleetRule>) => {
  const { shown, more } = usePaged(rows, REST, total)
  return (
    <>
      <Table className="ln-table e2e-table e2e-lines ui-rule-rows is-opening" label={label} sticky>
        <thead>
          <tr>
            <NameHead note={note}>Rule</NameHead>
            {fleet ? <RepoHead /> : null}
            <Th num className="e2e-w-num e2e-opt-attempts" tip="How many problems of it the newest run has.">
              Problems
            </Th>
            <Th
              num
              className="e2e-w-failed"
              tip="In how many of the runs that checked pages the rule found something."
            >
              <Ranked>Runs</Ranked>
            </Th>
          </tr>
        </thead>
        <tbody>
          {shown.map((r) => (
            <tr key={ruleKey(r)} className={ruleKey(r) === open ? 'is-open' : undefined}>
              <Td label="Rule">
                <Marked marks={<SeverityMark severity={r.severity} />}>
                  <RowName
                    to={to(r)}
                    repo={fleet ? r.repo : undefined}
                    sub={r.id}
                    tip={tipOf(r.title, [workflowName(r, true), r.id, r.tool].join(' · '))}
                  >
                    {r.title}
                  </RowName>
                </Marked>
                <RowGo />
              </Td>
              {fleet ? <RepoCell repo={r.repo} to={inRepo('accessibility', r.repo)} /> : null}
              <Td label="Problems" className="col-num mono e2e-opt-attempts">
                {count(r.problems)}
              </Td>
              <Td label="Runs" className="col-num mono">
                <span className="e2e-share">
                  <ShareBar
                    value={r.checked > 0 ? (100 * r.runs) / r.checked : 0}
                    text={`${count(r.runs)} of ${count(r.checked)}`}
                  />
                </span>
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {more}
    </>
  )
}

const toRun = ({ repo, latest }: FleetRepo): string | null =>
  latest &&
  runHref(
    { repo, id: latest.run_id, attempt: latest.run_attempt },
    { tab: 'tests', tests: { tool: latest.total ? INTERFACE : ACCESSIBILITY } },
  )

const movedText = (r: FleetRepo): string => {
  const move = moveOfRepo(r)
  return move ? `${move.way} ${move.text}` : ''
}

/** The workflows whose runs say something about the interface, the smallest share of used controls first; a row opens the newest run. */
export const WorkflowRows = ({ rows, label, fleet, note }: ListProps<FleetRepo>) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { shown, more } = usePaged(rows, REST)
  return (
    <>
      <Table className="ln-table e2e-table e2e-lines" label={label} sticky>
        <thead>
          <tr>
            <NameHead note={note}>Workflow</NameHead>
            {fleet ? <RepoHead /> : null}
            <Th
              num
              className="e2e-w-count e2e-opt-signs"
              tip="Views that a link leads to and no test opened."
            >
              Never opened
            </Th>
            <Th
              num
              className="e2e-w-num"
              tip="Accessibility problems on the views that the newest run checked."
            >
              Problems
            </Th>
            <Th num className="e2e-w-num e2e-opt-project">
              Newest run
            </Th>
            <UsedHead tip="How many controls at least one test of the newest run used, of those that the tests had in front of them." />
          </tr>
        </thead>
        <tbody>
          {shown.map((r) => {
            const { latest } = r
            const runs = plural(r.runs, 'run')
            const moved = movedText(r)
            return (
              <tr key={keyOf(r)}>
                <Td label="Workflow">
                  <RowName
                    to={toRun(r)}
                    repo={fleet ? r.repo : undefined}
                    sub={[runs, moved].filter(Boolean).join(' · ')}
                    tip={tipOf(
                      workflowName(r, true),
                      moved ? `${runs}, ${moved} since the first one of the time range` : runs,
                    )}
                  >
                    {r.workflow || r.repo}
                  </RowName>
                </Td>
                {fleet ? <RepoCell repo={r.repo} to={inRepo('workflows', r.repo)} /> : null}
                <Td label="Never opened" className="col-num mono e2e-opt-signs">
                  {latest?.total ? count(latest.unopened) : <NoFile />}
                </Td>
                <Td label="Problems" className="col-num mono">
                  {latest?.problems ? (
                    count(sumOf(latest.problems))
                  ) : (
                    <Missing how="No accessibility tool checked the newest run." />
                  )}
                </Td>
                <Td label="Newest run" className="col-num mono e2e-opt-project">
                  {latest?.at ? <RelativeTime at={latest.at} now={now} /> : '–'}
                </Td>
                <Td label="In use" className="col-num mono">
                  {latest?.total ? <Used of={latest.total} /> : <NoFile />}
                </Td>
              </tr>
            )
          })}
        </tbody>
      </Table>
      {more}
    </>
  )
}

const NoFile = () => <Missing how="The newest run left no interface file." />
