import { bytes, dateTime, plural, relative, until } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { isNotFound } from '../../lib/problem'
import { safeHref } from '../../lib/safeHref'
import './artifacts.css'
import { Badge, Cell, Empty, ErrorState, LinkButton, Note, Skeleton, Table, Td, Th, Tip } from '../../ui'
import type { RunKey } from '../../api/api'
import {
  downloadUrl,
  useRunArtifactsQuery,
  type RunArtifact,
  type RunArtifacts as Listing,
} from './runExtrasApi'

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
    <Td className="art-name">{a.name}</Td>
    <Td className="art-fact col-num mono">{bytes(a.size_bytes)}</Td>
    <Td className="art-fact mono">
      <span className="art-word">created </span>
      {stamp(a.created_at, now, relative)}
    </Td>
    <Td className="art-fact mono">
      {a.expired ? (
        <Badge tone="warn">Expired</Badge>
      ) : (
        <>
          <span className="art-word">expires </span>
          {stamp(a.expires_at, now, until)}
        </>
      )}
    </Td>
    <Td className="art-get">
      {link && !a.expired ? (
        <LinkButton href={link} icon="download" external label={`Download ${a.name} from GitHub`}>
          Download
        </LinkButton>
      ) : null}
    </Td>
  </tr>
)

/** The artifacts table: each one downloads from its own page at GitHub, an expired one is gone there, and a cut list says so. */
export const ArtifactList = ({ data, now }: { data: Listing; now: number }) => (
  <>
    <Table label="Artifacts" sticky stack className="artifacts-table">
      <thead>
        <tr>
          <Th>Name</Th>
          <Th num>Size</Th>
          <Th>Created</Th>
          <Th tip="GitHub deletes an artifact on the day it expires.">Expires</Th>
          <Th>
            <span className="visually-hidden">Download</span>
          </Th>
        </tr>
      </thead>
      <tbody>
        {data.artifacts.map((a) => (
          <Row key={a.id} a={a} now={now} link={downloadUrl(data.url, a.id)} />
        ))}
      </tbody>
    </Table>
    {data.truncated ? (
      <Note icon="alert" tone="warn">
        The run has more artifacts than this list shows. The rest is on GitHub.
      </Note>
    ) : null}
  </>
)

/** The artifacts a run uploaded, read when the tab opens; the files stay at GitHub and download from there. */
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
      meta={list.length > 0 ? plural(list.length, 'artifact') : undefined}
      info="Files that the run kept after it ended, such as a build or a report. They download from GitHub, which asks for your account there. The screenshots, videos and traces of a browser test also open here, in the tab Tests."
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
        <Empty title="No artifacts">There is no list of artifacts for this run.</Empty>
      ) : isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : isLoading || !data ? (
        <Skeleton lines={6} />
      ) : list.length === 0 ? (
        <Empty title="No artifacts">
          A run can keep files, such as a build or a report, with the step actions/upload-artifact. This one
          kept none, or GitHub has deleted them.
        </Empty>
      ) : (
        <ArtifactList data={data} now={now} />
      )}
    </Cell>
  )
}
