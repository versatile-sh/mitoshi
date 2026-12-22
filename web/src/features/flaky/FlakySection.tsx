import { useState, type MouseEvent } from 'react'
import { useConfig } from '../../app/config'
import { timeQuery, useTimeRange } from '../../app/range'
import { href, runHref } from '../../app/route'
import { runIdLabel } from '../../lib/runName'
import { plural, shortSha } from '../../lib/format'
import { skippedText } from '../../model/skipped'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Badge,
  Button,
  Cell,
  ClipLink,
  Dialog,
  Drawer,
  DrawerHead,
  Empty,
  ErrorState,
  Meter,
  RepoName,
  RouteLink,
  Skeleton,
  RelativeTime,
  Sparkline,
  Tip,
  Table,
  Td,
  TextField,
  Th,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { FlakyShares } from './FlakyShares'
import { useFlakyHistoryQuery, useFlaky, useQuarantineMutation, useUnquarantineMutation } from './api'
import { flipPct, flipTone, historyPoints, impactOf, observationsOf, testKey } from './derive'
import type { PanelSizing } from '../../ui'
import type { FlakyCoverage, FlakyTest } from './types'
import '../bounded.css'
import './flaky.css'

const coverageNote = (c: FlakyCoverage): string =>
  `${c.runs_with_reports} of ${c.runs_scanned} runs had a report` +
  (c.runs_failed > 0 ? `, ${c.runs_failed} could not be read` : '') +
  (c.skipped.length > 0 ? `, reports left out: ${skippedText(c.skipped)}` : '') +
  (c.pending ? `, ${c.pending} still loading` : '') +
  (c.truncated ? ', newest runs only' : '')

const NoReports = ({ coverage: { globs, skipped } }: { coverage: FlakyCoverage }) =>
  skipped.length > 0 ? (
    <GuidedEmpty
      title="No test report could be used"
      why={`The runs have test reports, but each one was left out: ${skippedText(skipped)}.`}
      action={docsAction('CONFIG.md', 'Configure the test reports', '#tests')}
    />
  ) : (
    <GuidedEmpty
      title="No JUnit reports found"
      why={
        <>
          Flaky tests are found in the JUnit reports of the runs. Upload one with{' '}
          <span className="mono">actions/upload-artifact</span> under a name that matches{' '}
          <span className="mono">{globs.join(', ') || '*junit*'}</span>.
        </>
      }
      action={docsAction('CONFIG.md', 'Configure the artifact names', '#tests')}
    />
  )

type Quarantining = { allowed: true } | { allowed: false; reason: string }

const useQuarantining = (): Quarantining => {
  const config = useConfig()
  if (config.mode === 'local' || (config.mode === 'server' && (config.roles ?? []).includes('admin')))
    return { allowed: true }
  return {
    allowed: false,
    reason:
      config.mode === 'server'
        ? 'Only an admin of this workspace can quarantine or lift a test.'
        : 'Quarantine is not available in the demo.',
  }
}

type HistoryProps = {
  test: FlakyTest
  quarantine: Quarantining
  lifting: boolean
  onClose: () => void
  onQuarantine: (t: FlakyTest) => void
  onLift: (t: FlakyTest) => void
}

const QuarantineAction = ({
  test,
  quarantine,
  lifting,
  onQuarantine,
  onLift,
}: Omit<HistoryProps, 'onClose'>) => {
  const button = test.quarantined ? (
    <Button variant="secondary" disabled={!quarantine.allowed || lifting} onClick={() => onLift(test)}>
      Lift quarantine
    </Button>
  ) : (
    <Button variant="secondary" disabled={!quarantine.allowed} onClick={() => onQuarantine(test)}>
      Quarantine
    </Button>
  )
  return quarantine.allowed ? button : <Tip tip={quarantine.reason}>{button}</Tip>
}

const TREND_RUNS = 6

const History = ({ test, onClose, ...actions }: HistoryProps) => {
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isLoading, isError, error, refetch } = useFlakyHistoryQuery({
    repo: test.repo,
    suite: test.suite,
    name: test.name,
    ...timeQuery(time),
  })
  const seen = data ? observationsOf(test, data.observations) : []
  const impact = data ? impactOf(seen) : null
  return (
    <Drawer open onClose={onClose} label={`History of ${test.name}`} side="end" className="fk-drawer">
      <div className="drawer-frame">
        <DrawerHead
          title={test.name}
          closeLabel="Close history"
          onClose={onClose}
          sub={[test.repo, test.suite, test.project].filter(Boolean).map((part) => (
            <span key={part}>{part}</span>
          ))}
          actions={<QuarantineAction test={test} {...actions} />}
        />
        <dl className="drawer-facts">
          <div>
            <dt>Failed, then passed</dt>
            <dd>
              <strong>{test.flips}</strong> of {plural(test.shas, 'commit')}
            </dd>
          </div>
          <div>
            <dt>Still failed at the end</dt>
            <dd>
              <strong>{impact ? impact.failed : '–'}</strong>
              {impact ? ` of ${plural(impact.total, 'run')}` : ''}
            </dd>
          </div>
          <div>
            <dt>Last seen</dt>
            <dd>
              <strong>{test.last_seen ? <RelativeTime at={test.last_seen} now={now} short /> : '–'}</strong>
            </dd>
          </div>
        </dl>
        <div className="drawer-body">
          {test.quarantine?.reason ? <p className="muted">Quarantined: {test.quarantine.reason}</p> : null}
          {isLoading ? <Skeleton lines={6} /> : null}
          {isError && data === undefined ? <ErrorState error={error} onRetry={() => void refetch()} /> : null}
          {data ? (
            seen.length === 0 ? (
              <Empty title="No observation in this range" />
            ) : (
              <>
                {seen.length < TREND_RUNS ? null : (
                  <Sparkline points={historyPoints(seen)} label={`Outcomes of ${test.name}, oldest first`} />
                )}
                <Table className="fk-obs" label={`Observations of ${test.name}`}>
                  <thead>
                    <tr>
                      <Th>Run</Th>
                      <Th>Commit</Th>
                      <Th>Outcome</Th>
                      <Th num>When</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {seen.map((o) => (
                      <tr key={`${o.run_id}-${o.attempt}-${o.project ?? ''}`}>
                        <Td>
                          <RouteLink
                            className="row-link"
                            to={runHref({ repo: test.repo, id: o.run_id, attempt: o.attempt })}
                          >
                            {o.workflow || runIdLabel(o.run_id)}
                          </RouteLink>
                          <span className="fk-run-id">
                            {[o.workflow ? runIdLabel(o.run_id) : '', test.project ? '' : o.project]
                              .filter(Boolean)
                              .join(' · ')}
                          </span>
                        </Td>
                        <Td className="mono">{shortSha(o.sha) || '–'}</Td>
                        <Td className="fk-outcome">
                          <Badge
                            tone={
                              o.status === 'passed' ? 'ok' : o.status === 'skipped' ? 'neutral' : 'danger'
                            }
                          >
                            {o.status}
                          </Badge>
                          {o.flip ? (
                            <Badge tone="warn" title="This commit both failed and passed this test">
                              flipped
                            </Badge>
                          ) : null}
                        </Td>
                        <Td className="mono col-num">{o.at ? <RelativeTime at={o.at} now={now} /> : '–'}</Td>
                      </tr>
                    ))}
                  </tbody>
                </Table>
              </>
            )
          ) : null}
        </div>
      </div>
    </Drawer>
  )
}

const QuarantineDialog = ({ test, onClose }: { test: FlakyTest; onClose: () => void }) => {
  const [reason, setReason] = useState('')
  const [quarantine, { isLoading, isError, error }] = useQuarantineMutation()
  return (
    <Dialog open onClose={onClose} title="Quarantine this test">
      <form
        className="fk-form"
        onSubmit={(e) => {
          e.preventDefault()
          void quarantine({
            repo: test.repo,
            suite: test.suite,
            name: test.name,
            ...(test.file ? { file: test.file } : {}),
            ...(reason.trim() ? { reason: reason.trim() } : {}),
          })
            .unwrap()
            .then(onClose, () => undefined)
        }}
      >
        <p>
          <span className="mono">{test.name}</span> in <span className="mono">{test.repo}</span> will be
          reported apart, and its failures stop counting as a regression in diagnosis and alerts. The change
          is recorded in the audit log.
        </p>
        <TextField
          label="Reason"
          value={reason}
          onChange={setReason}
          maxLength={500}
          placeholder="Issue or ticket that tracks the fix"
        />
        {isError ? <ErrorState error={error} /> : null}
        <div className="fk-form-actions">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={isLoading}>
            Quarantine
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

type RowProps = {
  test: FlakyTest
  showRepo: boolean
  now: number
  onHistory: (t: FlakyTest) => void
}

const opensHistory = (target: EventTarget): boolean =>
  !(target instanceof Element && target.closest('a, button'))

const Row = ({ test: t, showRepo, now, onHistory }: RowProps) => (
  <tr
    className={t.runs > 0 ? 'fk-row is-clickable' : 'fk-row'}
    {...(t.runs > 0 ? { onClick: (e: MouseEvent) => opensHistory(e.target) && onHistory(t) } : {})}
  >
    <Td label="Test">
      <span className="dt-cell">
        <span className="fk-id">
          <ClipText
            className="fk-name"
            tip={
              <span className="ln-tip">
                <span>{t.name}</span>
                <span className="ln-tip-meta">
                  {[t.suite, t.project, t.file, t.quarantine?.reason].filter(Boolean).join(' · ')}
                </span>
              </span>
            }
          >
            {t.name}
          </ClipText>
          {showRepo ? <span className="fk-where">{nameOf(t.repo)}</span> : null}
        </span>
        {t.project ? <Badge tone="neutral">{t.project}</Badge> : null}
      </span>
    </Td>
    {showRepo ? (
      <Td label="Repository" className="fk-col-repo">
        <ClipLink to={href({ name: 'flaky', repo: t.repo })} tip={t.repo} className="ln-quiet">
          <RepoName repo={t.repo} />
        </ClipLink>
      </Td>
    ) : null}
    <Td label="Flip rate" className="col-num">
      {t.shas > 0 ? (
        <Badge
          tone={flipTone(t.flip_rate)}
          title={`${t.flips} of ${plural(t.shas, 'commit')} failed and passed`}
        >
          {flipPct(t.flip_rate)}
        </Badge>
      ) : (
        <span className="muted">–</span>
      )}
    </Td>
    <Td label="Last seen" className="mono col-num fk-opt-seen">
      {t.last_seen ? <RelativeTime at={t.last_seen} now={now} /> : '–'}
    </Td>
    <Td label="Actions" className="fk-actions">
      {t.runs > 0 ? (
        <Button variant="ghost" icon="list" aria-label={`History of ${t.name}`} onClick={() => onHistory(t)}>
          History
        </Button>
      ) : null}
    </Td>
  </tr>
)

const Ranking = ({
  id,
  title,
  info,
  rows,
  none,
  meta,
  showRepo,
  size,
  ...rowProps
}: {
  id: string
  title: string
  info: string
  rows: FlakyTest[]
  none: string
  meta: string
  showRepo: boolean
  size: PanelSizing
} & Omit<RowProps, 'test' | 'showRepo'>) => {
  return (
    <Cell id={id} scroll {...size} title={title} info={info} meta={meta} data={rows}>
      {rows.length === 0 ? (
        <Empty title={none} />
      ) : (
        <Table className="ln-table fk-table" label={title} sticky>
          <thead>
            <tr>
              <Th>Test</Th>
              {showRepo ? <Th className="fk-col-repo">Repository</Th> : null}
              <Th
                num
                className="fk-col-rate"
                tip="Commits where the test failed and passed, over the commits it ran on."
              >
                Flip rate
              </Th>
              <Th num className="ln-w-age fk-opt-seen">
                Last seen
              </Th>
              <Th className="fk-col-actions">
                <span className="visually-hidden">Actions</span>
              </Th>
            </tr>
          </thead>
          <tbody>
            {rows.map((t) => (
              <Row key={testKey(t)} test={t} showRepo={showRepo} {...rowProps} />
            ))}
          </tbody>
        </Table>
      )}
    </Cell>
  )
}

/** Shows scan coverage and flaky tests for the selected repositories. */
export function FlakySection({ repo = '' }: { repo?: string }) {
  const { data, isLoading, isError, error, refetch } = useFlaky(repo)
  const now = useNow(RELATIVE_TICK_MS)
  const quarantine = useQuarantining()
  const [history, setHistory] = useState<FlakyTest | null>(null)
  const [quarantining, setQuarantining] = useState<FlakyTest | null>(null)
  const [lift, { isLoading: lifting, isError: liftFailed, error: liftError }] = useUnquarantineMutation()
  if (isError && data === undefined)
    return (
      <Cell id="flaky-error" body="list" size="s" title="Flaky tests">
        <ErrorState error={error} onRetry={refetch} />
      </Cell>
    )
  if (isLoading || data === undefined)
    return (
      <Cell id="flaky-loading" body="list" size="s" title="Flaky tests" data={[]}>
        <Skeleton lines={4} />
      </Cell>
    )
  const meta = coverageNote(data.coverage)
  if ((data.coverage.pending ?? 0) > 0 && data.tests.length === 0 && data.quarantined.length === 0)
    return (
      <Cell id="flaky-scanning" size="s" title="Scanning test reports" meta={meta} data={[]}>
        <div className="fk-scan" role="status">
          <Badge tone="neutral">Scan in progress</Badge>
          <Meter
            value={
              data.coverage.runs_considered > 0
                ? (100 * data.coverage.runs_scanned) / data.coverage.runs_considered
                : 0
            }
            label="Runs scanned for JUnit reports"
            indeterminate={data.coverage.runs_considered === 0}
          />
          <p className="muted">
            Results appear as reports arrive. {plural(data.coverage.pending ?? 0, 'run')} still loading.
          </p>
        </div>
      </Cell>
    )
  if (data.coverage.runs_failed > 0 && data.coverage.runs_with_reports === 0 && data.quarantined.length === 0)
    return (
      <Cell id="flaky-unavailable" size="s" title="Report coverage incomplete" meta={meta} data={[]}>
        <GuidedEmpty
          title="Some runs could not be read"
          why="No readable JUnit report is available yet. Retry the scan before changing your artifact setup."
          action={{ kind: 'button', label: 'Retry scan', onClick: refetch }}
        />
      </Cell>
    )
  if (data.coverage.runs_with_reports === 0 && data.quarantined.length === 0)
    return (
      <Cell id="flaky" size="s" title="Flaky tests" meta={meta} data={[]}>
        <NoReports coverage={data.coverage} />
      </Cell>
    )
  const common = {
    now,
    onHistory: setHistory,
    showRepo: repo === '',
  }
  return (
    <div className="fk-grid fill-host">
      <FlakyShares report={data} />
      <Ranking
        id="flaky"
        title="Flaky tests"
        info="Tests that failed and passed on the same commit, in different runs or on a retry. The flip rate is the share of the commits they ran on that did both."
        size={
          data.quarantined.length > 0
            ? { size: 'flow', reason: 'The ranking is the content of this page, which scrolls.' }
            : { size: 'grow' }
        }
        rows={data.tests}
        none="No flaky test found in the scanned runs."
        meta={meta}
        {...common}
      />
      {data.quarantined.length > 0 ? (
        <Ranking
          id="flaky-quarantined"
          title="Quarantined"
          info="Tests an admin set aside. Their failures are listed apart and do not count as a regression."
          size={{ size: 'grow' }}
          rows={data.quarantined}
          none="Nothing is quarantined."
          meta={plural(data.quarantined.length, 'test')}
          {...common}
        />
      ) : null}
      {liftFailed ? <ErrorState error={liftError} /> : null}
      {history ? (
        <History
          test={history}
          quarantine={quarantine}
          lifting={lifting}
          onClose={() => setHistory(null)}
          onQuarantine={(t) => {
            setHistory(null)
            setQuarantining(t)
          }}
          onLift={(t) => {
            setHistory(null)
            void lift({ repo: t.repo, suite: t.suite, name: t.name })
          }}
        />
      ) : null}
      {quarantining ? <QuarantineDialog test={quarantining} onClose={() => setQuarantining(null)} /> : null}
    </div>
  )
}
