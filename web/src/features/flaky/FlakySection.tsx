import { useState } from 'react'
import { useConfig } from '../../app/config'
import { timeQuery, useTimeRange } from '../../app/range'
import { href, runHref } from '../../app/route'
import { plural, relative, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import {
  Badge,
  Button,
  Cell,
  ClipLink,
  Dialog,
  Drawer,
  Empty,
  ErrorState,
  RepoName,
  RouteLink,
  Skeleton,
  Sparkline,
  Table,
  Td,
  TextField,
  Th,
} from '../../ui'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { useFlakyHistoryQuery, useFlaky, useQuarantineMutation, useUnquarantineMutation } from './api'
import { flipPct, flipTone, historyPoints, testKey } from './derive'
import type { FlakyCoverage, FlakyTest } from './types'
import './flaky.css'

const coverageNote = (c: FlakyCoverage): string =>
  `${c.runs_with_reports} of ${c.runs_scanned} runs had a report` +
  (c.runs_failed > 0 ? `, ${c.runs_failed} could not be read` : '') +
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
                        <RouteLink to={runHref({ repo: test.repo, id: o.run_id, attempt: o.attempt })}>
                          #{o.run_id}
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
                      <Td className="mono col-num">{o.at ? relative(o.at, now) : '–'}</Td>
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
      <span className="fk-name" title={`${t.suite} · ${t.name}${t.file ? ` (${t.file})` : ''}`}>
        {t.name}
      </span>
      <span className="fk-suite mono muted">{t.suite}</span>
      {showRepo ? (
        <ClipLink to={href({ name: 'flaky', repo: t.repo })} tip={t.repo} className="fk-repo">
          <RepoName repo={t.repo} />
        </ClipLink>
      ) : null}
      {t.quarantine?.reason ? <span className="fk-reason muted">{t.quarantine.reason}</span> : null}
    </Td>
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
      {t.shas > 0 ? <span className="fk-of mono muted">{`${t.flips}/${t.shas}`}</span> : null}
    </Td>
    <Td label="Last seen" className="mono col-num">
      {t.last_seen ? relative(t.last_seen, now) : '–'}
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
  ...rowProps
}: {
  id: string
  title: string
  info: string
  rows: FlakyTest[]
  none: string
  meta: string
  showRepo: boolean
} & Omit<RowProps, 'test' | 'showRepo'>) => (
  <Cell id={id} scroll title={title} info={info} meta={meta} data={rows}>
    {rows.length === 0 ? (
      <Empty title={none} />
    ) : (
      <Table className="fk-table" label={title}>
        <thead>
          <tr>
            <Th>Test</Th>
            <Th num tip="Commits where the test failed and passed, over the commits it ran on.">
              Flip rate
            </Th>
            <Th num>Last seen</Th>
            <Th>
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

/** The tests that failed and passed on the same commit, flakiest first, for one repository or the active organization; an admin quarantines a test from it. */
export const FlakySection = ({ repo = '' }: { repo?: string }) => {
  const { data, isLoading, isError, error, refetch } = useFlaky(repo)
  const now = useNow(RELATIVE_TICK_MS)
  const canQuarantine = useCanQuarantine()
  const [history, setHistory] = useState<FlakyTest | null>(null)
  const [quarantining, setQuarantining] = useState<FlakyTest | null>(null)
  const [lift, { isLoading: lifting, isError: liftFailed, error: liftError }] = useUnquarantineMutation()
  if (isError && data === undefined)
    return (
      <Cell id="flaky-error" body="list" title="Flaky tests">
        <ErrorState error={error} onRetry={refetch} />
      </Cell>
    )
  if (isLoading || data === undefined)
    return (
      <Cell id="flaky-loading" body="list" title="Flaky tests" data={[]}>
        <Skeleton lines={4} />
      </Cell>
    )
  const meta = coverageNote(data.coverage)
  if (data.coverage.runs_with_reports === 0 && data.quarantined.length === 0)
    return (
      <Cell id="flaky" title="Flaky tests" meta={meta} data={[]}>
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
    <div className="fk-grid">
      <Ranking
        id="flaky"
        title="Flaky tests"
        info="Tests that failed and passed on the same commit, in different runs or on a retry. The flip rate is the share of the commits they ran on that did both."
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
