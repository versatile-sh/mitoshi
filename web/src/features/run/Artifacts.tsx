import { bytes, dateTime, plural, relative, until } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { isNotFound } from '../../lib/problem'
import { safeHref } from '../../lib/safeHref'
import { Badge, Cell, Empty, ErrorState, LinkButton, Note, Skeleton, Table, Td, Th, Tip } from '../../ui'
import type { RunKey } from '../../api/api'
import { useRunArtifactsQuery, type RunArtifact, type RunArtifacts as Listing } from './runExtrasApi'

const stamp = (iso: string | undefined, now: number, phrase: (iso: string, now: number) => string) =>
  iso ? (
    <Tip tip={dateTime(Date.parse(iso))}>
      <span>{phrase(iso, now)}</span>
    </Tip>
  ) : (
    <span className="muted">–</span>
  )

const Row = ({ a, now, link }: { a: RunArtifact; now: number; link: string | undefined }) => (
  <tr className={a.expired ? 'is-skipped' : undefined}>
    <Td className="col-main">
      <span className="step-text">{a.name}</span>
    </Td>
    <Td label="Size" className="col-num mono">
      {bytes(a.size_bytes)}
    </Td>
    <Td label="Created" className="mono">
      {stamp(a.created_at, now, relative)}
    </Td>
    <Td label="Expires" className="mono">
      {a.expired ? <Badge tone="warn">expired</Badge> : stamp(a.expires_at, now, until)}
    </Td>
    <Td label="Download">
      {link && !a.expired ? (
        <LinkButton href={link} icon="download" external label={`Open ${a.name} on GitHub`}>
          Download
        </LinkButton>
      ) : (
        <span className="muted">–</span>
      )}
    </Td>
  </tr>
)

/** The artifacts table; an expired artifact has no download and a cut list says so. */
export const ArtifactList = ({ data, link, now }: { data: Listing; link: string | undefined; now: number }) => (
  <>
    <Table label="Artifacts" sticky stack className="artifacts-table">
      <thead>
        <tr>
          <Th className="col-main">Name</Th>
          <Th num>Size</Th>
          <Th>Created</Th>
          <Th tip="Hover for the exact time. The provider deletes an artifact when it expires.">Expires</Th>
          <Th>Download</Th>
        </tr>
      </thead>
      <tbody>
        {data.artifacts.map((a) => (
          <Row key={a.id} a={a} now={now} link={link} />
        ))}
      </tbody>
    </Table>
    {data.truncated ? (
      <Note icon="alert" tone="warn">
        The run has more artifacts than this list shows. Open the run on GitHub for the rest.
      </Note>
    ) : null}
  </>
)

/** The artifacts a run uploaded, read when the tab opens; each links to the provider's artifact list for the download. */
export const RunArtifacts = ({ run }: { run: RunKey }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isLoading, isError, error, refetch } = useRunArtifactsQuery(run)
  const link = safeHref(data?.url)
  const list = data?.artifacts ?? []
  const missing = isError && isNotFound(error)
  return (
    <Cell
      id="run-artifacts"
      size="fill"
      body="list"
      title="Artifacts"
      meta={data ? plural(list.length, 'artifact') : undefined}
      info="The files this run uploaded, with their size and when they expire. Downloads happen on GitHub; only the screenshots, videos and traces of a browser test open here, in the Tests tab."
      {...(data ? { data: list } : {})}
      actions={
        link ? (
          <LinkButton href={link} icon="external" external label="Open the run artifacts on GitHub">
            Open on GitHub
          </LinkButton>
        ) : undefined
      }
    >
      {missing ? (
        <Note icon="info">This source does not list artifacts for this run.</Note>
      ) : isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : isLoading || !data ? (
        <Skeleton lines={6} />
      ) : list.length === 0 ? (
        <Empty title="No artifacts">This run uploaded no artifacts, or they were already deleted.</Empty>
      ) : (
        <ArtifactList data={data} link={link} now={now} />
      )}
    </Cell>
  )
}
