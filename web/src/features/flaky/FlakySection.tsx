import { useState, type MouseEvent } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { skippedText } from '../../model/skipped'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Badge,
  Button,
  Cell,
  ClipLink,
  Empty,
  ErrorState,
  Meter,
  RepoName,
  Skeleton,
  RelativeTime,
  Tip,
  Table,
  Td,
  Th,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { FlakyShares } from './FlakyShares'
import { useFlaky, useUnquarantineMutation } from './api'
import { flipPct, flipTone, testKey } from './derive'
import { History } from './History'
import { endText, quarantineText } from './quarantine'
import { QuarantineDialog, useQuarantining } from './Quarantining'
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

type ActionProps = {
  test: FlakyTest
  quarantine: ReturnType<typeof useQuarantining>
  lifting: boolean
  onQuarantine: (t: FlakyTest) => void
  onLift: (t: FlakyTest) => void
}

const QuarantineAction = ({ test, quarantine, lifting, onQuarantine, onLift }: ActionProps) => {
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
    data-context={href({ name: 'repo', repo: t.repo, tab: 'overview' })}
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
        {t.quarantine ? (
          <Badge tone={t.quarantine.expired ? 'warn' : 'neutral'} title={quarantineText(t.quarantine)}>
            {endText(t.quarantine)}
          </Badge>
        ) : null}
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
          onClose={() => setHistory(null)}
          actions={
            <QuarantineAction
              test={history}
              quarantine={quarantine}
              lifting={lifting}
              onQuarantine={(t) => {
                setHistory(null)
                setQuarantining(t)
              }}
              onLift={(t) => {
                setHistory(null)
                void lift({ repo: t.repo, suite: t.suite, name: t.name })
              }}
            />
          }
        />
      ) : null}
      {quarantining ? (
        <QuarantineDialog
          target={{
            repo: quarantining.repo,
            suite: quarantining.suite,
            name: quarantining.name,
            ...(quarantining.file ? { file: quarantining.file } : {}),
          }}
          onClose={() => setQuarantining(null)}
        />
      ) : null}
    </div>
  )
}
