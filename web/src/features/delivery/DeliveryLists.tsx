import { useMemo } from 'react'
import type { DeliveryList } from '../../app/performance'
import { runHref } from '../../app/route'
import { exact } from '../../lib/chart/forms/exact'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { duration, shortSha, span } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Badge, Cell, ClipLink, RelativeTime, RepoName, Segmented, Table, Td, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { NothingFound } from '../performance/NothingFound'
import { OutLink } from '../performance/OutLink'
import { usePanelInView } from '../performance/panel'
import type { PanelSize } from '../performance/ViewBody'
import {
  failuresOf,
  outcomeLook,
  type Delivery,
  type Deploy,
  type DeployedChange,
  type RepoDelivery,
} from './delivery'
import { DeliveryRepos } from './DeliveryRepos'
import { DeployPicker, ShareDeploy, type Choose } from './DeployPicker'

/** The panel the figures lead to. */
export const LIST = 'delivery-list'

const DeployName = ({ d, named }: { d: Deploy; named: boolean }) => {
  const text = d.ref && d.ref !== d.sha ? `${d.ref} ${shortSha(d.sha)}` : shortSha(d.sha)
  const tip = `${d.repo}, ${d.ref ? `${d.ref}, ` : ''}commit ${shortSha(d.sha)}`
  return (
    <span className="pf-pair">
      {d.run ? (
        <ClipLink className="dt-name mono row-link" to={runHref(d.run)} tip={`Open the run: ${tip}`}>
          {text}
        </ClipLink>
      ) : d.url ? (
        <OutLink className="dt-name mono row-link" to={d.url} tip={`Open on GitHub: ${tip}`}>
          {text}
        </OutLink>
      ) : (
        <ClipText className="dt-name mono" tip={tip}>
          {text}
        </ClipText>
      )}
      {named ? (
        <span className="pf-sub clip">
          <RepoName repo={d.repo} />
        </span>
      ) : null}
    </span>
  )
}

const deployKey = (d: Deploy): string => `${d.repo}/${d.id}/${d.at}`

const Deploys = ({ all, named, label }: { all: readonly Deploy[]; named: boolean; label: string }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { rows, waiting } = useFirstRows(all, deployKey)
  return (
    <Table label={label} className="delivery-deploys" density="tight" sticky stack="lines">
      <thead>
        <tr>
          <th scope="col">Deploy</th>
          <th scope="col">Result</th>
          <Th num>Changes</Th>
          <Th num tip="From when it was asked for to when it ended.">
            Took
          </Th>
          <Th num tip="From the end of a failed deploy to the end of the next good one.">
            Restored in
          </Th>
          <Th num>Ended</Th>
        </tr>
      </thead>
      <tbody style={roomFor(waiting)}>
        {rows.map((d) => {
          const look = outcomeLook[d.outcome]
          return (
            <tr key={deployKey(d)}>
              <Td className="col-main">
                <DeployName d={d} named={named} />
              </Td>
              <Td className="col-lead" label="Result">
                <Badge tone={look.tone} title={look.why}>
                  {look.text}
                </Badge>
              </Td>
              <Td className="col-num mono" label="Changes" unit={d.changes === 1 ? 'change' : 'changes'}>
                {d.changes}
              </Td>
              <Td className="col-num mono" label="Took" unit="to finish">
                {duration((Date.parse(d.doneAt) - Date.parse(d.at)) / 1000)}
              </Td>
              <Td
                className={d.outcome === 'success' ? 'col-num mono is-none' : 'col-num mono'}
                label="Restored in"
                unit={d.restoreS === null ? 'restored' : 'to restore'}
              >
                {d.outcome === 'success' ? (
                  <span className="muted">–</span>
                ) : d.restoreS === null ? (
                  'Not yet'
                ) : (
                  span(d.restoreS)
                )}
              </Td>
              <Td className="col-num" label="Ended">
                <RelativeTime at={d.doneAt} now={now} />
              </Td>
            </tr>
          )
        })}
      </tbody>
    </Table>
  )
}

const changeKey = (c: DeployedChange): string => `${c.repo}/${c.number}`

const Changes = ({ all, named }: { all: readonly DeployedChange[]; named: boolean }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { rows, waiting } = useFirstRows(all, changeKey)
  return (
    <Table
      label="Changes that were deployed"
      className="delivery-changes"
      density="tight"
      sticky
      stack="lines"
    >
      <thead>
        <tr>
          <th scope="col">Change</th>
          <Th num tip="From the first commit to the merge.">
            To merge
          </Th>
          <Th num tip="From the merge to the end of the deploy that carried it.">
            To deploy
          </Th>
          <Th num>Lead time</Th>
          <Th num>Deployed</Th>
        </tr>
      </thead>
      <tbody style={roomFor(waiting)}>
        {rows.map((c) => (
          <tr key={changeKey(c)}>
            <Td className="col-main">
              <span className="pf-pair">
                <OutLink
                  className="dt-name row-link"
                  to={c.url}
                  tip={`Open on GitHub: ${c.repo} #${c.number}, ${c.title}`}
                >
                  {c.title}
                </OutLink>
                <span className="pf-sub clip">
                  {`#${c.number}${c.author ? ` by ${c.author}` : ''}`}
                  {named ? (
                    <>
                      , <RepoName repo={c.repo} />
                    </>
                  ) : null}
                </span>
              </span>
            </Td>
            <Td className="col-num mono" label="To merge" unit="to merge">
              {span(c.mergeS)}
            </Td>
            <Td className="col-num mono" label="To deploy" unit="to deploy">
              {span(Math.max(0, c.leadS - c.mergeS))}
            </Td>
            <Td className="col-num col-lead mono" label="Lead time" unit="lead time">
              {span(c.leadS)}
            </Td>
            <Td className="col-num" label="Deployed">
              <RelativeTime at={c.deployedAt} now={now} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const lists: Record<DeliveryList, { label: string; info: string; none: string; why: string }> = {
  repositories: {
    label: 'Repositories',
    info: 'What counts as a deploy of each repository, and its own four figures. The figures above add up the repositories that have one.',
    none: 'No repository was read yet',
    why: 'A repository is listed once GitHub answered for it.',
  },
  deploys: {
    label: 'Deploys',
    info: 'The deploys the figures above were counted from, the newest first.',
    none: 'No deploy in this range',
    why: 'Deploys appear here once one finished inside the selected time range.',
  },
  changes: {
    label: 'Changes',
    info: 'The merged pull requests that a deploy of the range carried, the newest first.',
    none: 'No deployed change in this range',
    why: 'A change is listed once its pull request was merged and a deploy that ended well carried it.',
  },
  failures: {
    label: 'Failures',
    info: 'The deploys that ended with an error, were rolled back or carried a change that was reverted, the newest first.',
    none: 'No deploy failed in this range',
    why: 'A deploy counts as failed when it ended with an error, was rolled back or carried a change that was reverted.',
  },
}

/** The list the page starts on: the repositories, or the deploys of the only one. */
export const listOf = (asked: DeliveryList | undefined, one: boolean): DeliveryList =>
  one && (asked === undefined || asked === 'repositories') ? 'deploys' : (asked ?? 'repositories')

const Rows = ({ data, list, failed, one, onChoose }: RowsProps) => {
  switch (list) {
    case 'repositories':
      return <DeliveryRepos data={data} figures onChoose={onChoose} />
    case 'changes':
      return <Changes all={data.changes} named={!one} />
    case 'failures':
      return <Deploys all={failed} named={!one} label="Deploys that failed" />
    default:
      return <Deploys all={data.deploys} named={!one} label="Deploys" />
  }
}

type RowsProps = {
  data: Delivery
  list: DeliveryList
  failed: readonly Deploy[]
  one: boolean
  onChoose: Choose
}

/** What this person chose for the one repository of the page, and whether the browser remembers it. */
export type Personal = { chosen: boolean; kept: boolean }

/** `offered` are the lists to choose from. */
export type DeliveryListsProps = {
  data: Delivery
  report: RepoDelivery | undefined
  personal: Personal
  list: DeliveryList
  offered: readonly DeliveryList[]
  size: PanelSize
  lines: readonly string[]
  csv: string
  onChoose: Choose
  onList: (list: DeliveryList) => void
}

/** The rows the figures were counted from: the repositories, the deploys, the changes they carried, or the failures. */
export const DeliveryLists = (p: DeliveryListsProps) => {
  const { data, report, personal, list, offered, size, lines, csv, onChoose, onList } = p
  const failed = useMemo(() => failuresOf(data.deploys), [data])
  const counts: Record<DeliveryList, number> = {
    repositories: data.repositories.length,
    deploys: data.now.finished,
    changes: data.now.changes,
    failures: data.now.failures,
  }
  const rows = {
    repositories: data.repositories,
    deploys: data.deploys,
    changes: data.changes,
    failures: failed,
  }[list]
  usePanelInView(LIST, list)
  return (
    <Cell
      id={LIST}
      title="Counted from"
      size={size}
      info={lists[list].info}
      data={rows}
      actions={
        <>
          {report ? <DeployPicker report={report} personal={personal.chosen} onChoose={onChoose} /> : null}
          {report && personal.chosen ? <ShareDeploy report={report} kept={personal.kept} /> : null}
          {offered.length > 1 ? (
            <Segmented
              label="List"
              value={list}
              options={offered.map((l) => ({
                value: l,
                label: `${lists[l].label} ${exact('count', counts[l])}`,
              }))}
              onChange={onList}
            />
          ) : null}
          {report ? <CsvLink to={csv} part /> : null}
        </>
      }
    >
      {rows.length === 0 ? (
        <NothingFound
          title={lists[list].none}
          why={lists[list].why}
          seen={{
            count: data.measured,
            unknown: lists[list === 'repositories' ? list : 'deploys'].none,
            missing: lines.filter(Boolean).join(' '),
          }}
        />
      ) : (
        <div className="pf-slot">
          <Rows data={data} list={list} failed={failed} one={report !== undefined} onChoose={onChoose} />
          <Evidence
            lines={[
              counts[list] > rows.length
                ? `The newest ${exact('count', rows.length)} of ${exact('count', counts[list])}.`
                : '',
              ...lines,
            ]}
          />
        </div>
      )}
    </Cell>
  )
}
