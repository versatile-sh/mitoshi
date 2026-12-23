import { useState } from 'react'
import { plural } from '../../lib/format'
import { isNotFound } from '../../lib/problem'
import { Badge, CopyButton, SearchField } from '../../ui'
import { Notice } from '../settings/Notice'
import { Fact } from '../settings/Setting'
import { Group, Sheet } from '../settings/Sheet'
import { useComplianceQuery } from './api'
import { licenseSummary, shortCommit, type Compliance } from './read'

const SEARCH_FROM = 8

const Build = ({ c }: { c: Compliance }) => (
  <Group id="build" title="This build" note="What the program was made from that answers you now.">
    <Fact label="Version">
      <span className="mono">{c.version}</span>
      {c.goVersion ? (
        <>
          , built with <span className="mono">{c.goVersion}</span>
        </>
      ) : null}
    </Fact>
    <Fact label="Commit" help="The state of the source it was built from.">
      {c.commit ? (
        <span className="st-copy">
          <span className="mono">{shortCommit(c.commit)}</span>
          <CopyButton text={c.commit} label={null} subject="the whole commit" />
        </span>
      ) : (
        'The build does not say it.'
      )}
      {c.dirty ? <Badge tone="warn">With changes that are in no commit</Badge> : null}
    </Fact>
    <Fact
      id="provenance"
      label="Provenance"
      help="A signed statement of how and where it was built."
      note={c.provenance.status === 'declared' ? c.provenance.note : null}
    >
      {c.provenance.status !== 'declared' ? (
        c.provenance.note || 'This build has none.'
      ) : c.provenance.ref ? (
        <span className="mono">{c.provenance.ref}</span>
      ) : (
        'This build has one.'
      )}
    </Fact>
  </Group>
)

const Parts = ({ c }: { c: Compliance }) => (
  <Group title="What is inside" note="The list of parts (SBOM) that the program carries with it.">
    <Fact
      id="sbom"
      label="List of parts"
      help="Every library in the program, with its licence."
      note={c.sbom.embedded ? undefined : c.sbom.note}
    >
      {c.sbom.embedded
        ? `${plural(c.sbom.components, 'part')}, as ${c.sbom.format}`
        : 'Only a release carries it.'}
    </Fact>
    {c.sbom.embedded ? (
      <Fact label="Their licences">{licenseSummary(c.sbom) || 'None is named.'}</Fact>
    ) : null}
  </Group>
)

const Dependencies = ({ c }: { c: Compliance }) => {
  const [query, setQuery] = useState('')
  const { direct, licensesAllowed, copyleft, preference, modules } = c.dependencies
  const shown = direct.filter((m) => m.path.toLowerCase().includes(query.trim().toLowerCase()))
  return (
    <Group
      title="Libraries"
      note={`${plural(modules, 'module')} of Go in this build.`}
      {...(direct.length >= SEARCH_FROM
        ? {
            tools: (
              <SearchField
                label="Search the libraries"
                placeholder="Search by name"
                value={query}
                onChange={setQuery}
              />
            ),
          }
        : {})}
    >
      <Fact
        id="dependencies"
        label="Licences that are allowed"
        note={preference ? `${preference.slice(0, 1).toUpperCase()}${preference.slice(1)}.` : null}
      >
        {licensesAllowed.join(', ') || 'None is named.'}
        {copyleft ? `. Copyleft: ${copyleft}.` : null}
      </Fact>
      {shown.length === 0 && direct.length > 0 ? (
        <p className="st-row muted">No library has that name.</p>
      ) : null}
      <ul className="st-list" aria-label="Libraries">
        {shown.map((m) => (
          <li key={m.path}>
            <Fact label={<span className="mono">{m.path}</span>}>
              <span className="mono">{m.version}</span>
            </Fact>
          </li>
        ))}
      </ul>
    </Group>
  )
}

const Verify = ({ c }: { c: Compliance }) =>
  c.links.length === 0 ? null : (
    <Group title="Check it yourself">
      <Fact label="Documents" help="How to verify a release, and what a reviewer asks for.">
        <ul className="st-lines">
          {c.links.map((l) => (
            <li key={l.url}>
              <a className="goes" href={l.url} target="_blank" rel="noreferrer noopener">
                {l.label}
              </a>
            </li>
          ))}
        </ul>
      </Fact>
    </Group>
  )

/** The section once its answer is here. */
export const ComplianceBody = ({ c }: { c: Compliance }) => (
  <Sheet tab="compliance">
    <Build c={c} />
    <Parts c={c} />
    <Dependencies c={c} />
    <Verify c={c} />
  </Sheet>
)

/** What this server was built from and what a reviewer can check: facts, not a certificate. */
export const CompliancePage = () => {
  const { data, isLoading, isError, error, refetch } = useComplianceQuery()
  if (isLoading) return <Notice tab="compliance" loading />
  if (isError && isNotFound(error))
    return (
      <Notice
        tab="compliance"
        title="Only an administrator or an auditor can open this"
        why="Ask an administrator of this server for one of the two roles."
      />
    )
  if (isError || !data) return <Notice tab="compliance" error={error} onRetry={() => void refetch()} />
  return <ComplianceBody c={data} />
}
