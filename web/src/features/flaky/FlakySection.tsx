import { useState } from 'react'
import { useConfig } from '../../app/config'
import { timeQuery, useTimeRange } from '../../app/range'
import { href, runHref } from '../../app/route'
import { plural, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { runIdLabel } from '../../lib/runName'
import {
  Badge,
  Button,
  Cell,
  ClipLink,
  Dialog,
  Drawer,
  Empty,
  ErrorState,
  Meter,
  RepoName,
  RouteLink,
  Skeleton,
  Sparkline,
  Table,
  Td,
  TextField,
  Th,
  RelativeTime,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { FlakyShares } from './FlakyShares'
import { useFlakyHistoryQuery, useFlaky, useQuarantineMutation, useUnquarantineMutation } from './api'
import { flipPct, flipTone, historyPoints, testKey } from './derive'
import type { PanelSizing } from '../../ui'
import type { FlakyCoverage, FlakyTest } from './types'
import '../bounded.css'
import './flaky.css'

const coverageNote = (c: FlakyCoverage): string =>
  `${c.runs_with_reports} of ${c.runs_scanned} runs had a report` +
  (c.runs_failed > 0 ? `, ${c.runs_failed} could not be read` : '') +
  (c.pending ? `, ${c.pending} still loading` : '') +
  (c.truncated ? ', newest runs only' : '')

const NoReports = ({ globs }: { globs: string[] }) => (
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

const useCanQuarantine = (): boolean => {
  const config = useConfig()
  return config.mode === 'local' || (config.mode === 'server' && (config.roles ?? []).includes('admin'))
}

const History = ({ test, onClose }: { test: FlakyTest; onClose: () => void }) => {
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isLoading, isError, error, refetch } = useFlakyHistoryQuery({
    repo: test.repo,
    suite: test.suite,
    name: test.name,
    ...timeQuery(time),
  })
  return (
    <Drawer open onClose={onClose} label={`History of ${test.name}`}>
      <div className="fk-history">
        <h2 className="fk-history-title">{test.name}</h2>
        <p className="muted mono">
          {test.repo} · {test.suite}
        </p>
        {isLoading ? <Skeleton lines={6} /> : null}
        {isError && data === undefined ? <ErrorState error={error} onRetry={() => void refetch()} /> : null}
        {data ? (
          data.observations.length === 0 ? (
            <Empty title="No observation in this range" />
          ) : (
            <>
              <Sparkline
                points={historyPoints(data.observations)}
                label={`Outcomes of ${test.name}, oldest first`}
              />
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
                  {data.observations.map((o) => (
                    <tr key={`${o.run_id}-${o.attempt}`}>
                      <Td>
                        <RouteLink
                          className="row-link"
                          to={runHref({ repo: test.repo, id: o.run_id, attempt: o.attempt })}
                        >
                          {runIdLabel(o.run_id)}
                        </RouteLink>
                        <span className="muted"> {o.workflow}</span>
                      </Td>
                      <Td className="mono">{shortSha(o.sha) || '–'}</Td>
                      <Td>
                        <Badge
                          tone={o.status === 'passed' ? 'ok' : o.status === 'skipped' ? 'neutral' : 'danger'}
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
  canQuarantine: boolean
  onHistory: (t: FlakyTest) => void
  onQuarantine: (t: FlakyTest) => void
  onLift: (t: FlakyTest) => void
  lifting: boolean
}

const Row = ({
  test: t,
  showRepo,
  now,
  canQuarantine,
  onHistory,
  onQuarantine,
  onLift,
  lifting,
}: RowProps) => (
  <tr>
    <Td label="Test">
      <ClipText
        className="fk-name"
        tip={
          <span className="ln-tip">
            <span>{t.name}</span>
            <span className="ln-tip-meta">
              {[t.suite, t.file, t.quarantine?.reason].filter(Boolean).join(' · ')}
            </span>
          </span>
        }
      >
        {t.name}
      </ClipText>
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
    <Td label="Last seen" className="mono col-num">
      {t.last_seen ? <RelativeTime at={t.last_seen} now={now} /> : '–'}
    </Td>
    <Td label="Actions" className="fk-actions">
      {t.runs > 0 ? (
        <Button
          variant="ghost"
          icon="list"
          aria-label={`History of ${t.name}`}
          onClick={() => onHistory(t)}
        />
      ) : null}
      {canQuarantine ? (
        t.quarantined ? (
          <Button variant="ghost" disabled={lifting} onClick={() => onLift(t)}>
            Lift
          </Button>
        ) : (
          <Button variant="ghost" onClick={() => onQuarantine(t)}>
            Quarantine
          </Button>
        )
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
              <Th num className="ln-w-age">
                Last seen
              </Th>
              <Th className="fk-col-actions">
                <span className="sr-only">Actions</span>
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
  const canQuarantine = useCanQuarantine()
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
        <NoReports globs={data.coverage.globs} />
      </Cell>
    )
  const common = {
    now,
    canQuarantine,
    onHistory: setHistory,
    onQuarantine: setQuarantining,
    onLift: (t: FlakyTest) => void lift({ repo: t.repo, suite: t.suite, name: t.name }),
    lifting,
    showRepo: repo === '',
  }
  return (
    <div className="fk-grid fill-host">
      <FlakyShares report={data} />
      <Ranking
        id="flaky"
        title="Flaky tests"
        info="Tests that failed and passed on the same commit, in different runs or on a retry. The flip rate is the share of the commits they ran on that did both."
        size={{ size: data.quarantined.length > 0 ? 'l' : 'fill' }}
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
          size={{ size: 'fill' }}
          rows={data.quarantined}
          none="Nothing is quarantined."
          meta={plural(data.quarantined.length, 'test')}
          {...common}
        />
      ) : null}
      {liftFailed ? <ErrorState error={liftError} /> : null}
      {history ? <History test={history} onClose={() => setHistory(null)} /> : null}
      {quarantining ? <QuarantineDialog test={quarantining} onClose={() => setQuarantining(null)} /> : null}
    </div>
  )
}
