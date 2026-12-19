import {
  Badge,
  Cell,
  ErrorState,
  KeyValueList,
  LinkButton,
  NoAccess,
  Page,
  Skeleton,
  Table,
  Tip,
} from '../../ui'
import { isNotFound } from '../../lib/problem'
import { useComplianceQuery } from './api'
import { licenseSummary, shortCommit, type Compliance } from './read'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import './compliance.css'

const Build = ({ c }: { c: Compliance }) => (
  <KeyValueList
    items={[
      { key: 'version', value: c.version },
      {
        key: 'commit',
        value: c.commit ? <Tip tip={c.commit}>{shortCommit(c.commit)}</Tip> : '–',
        hint: c.dirty ? 'Built from a tree with uncommitted changes.' : 'Built from a clean tree.',
      },
      { key: 'go', value: c.goVersion || '–' },
      {
        key: 'provenance',
        value:
          c.provenance.status === 'declared' ? (
            <Badge tone="info">Declared</Badge>
          ) : (
            <Badge tone="neutral">Not declared</Badge>
          ),
        hint: c.provenance.ref ? `${c.provenance.note} (${c.provenance.ref})` : c.provenance.note,
      },
    ]}
  />
)

const Sbom = ({ c }: { c: Compliance }) =>
  c.sbom.embedded ? (
    <KeyValueList
      items={[
        { key: 'format', value: c.sbom.format },
        { key: 'components', value: String(c.sbom.components) },
        { key: 'licenses', value: licenseSummary(c.sbom) || '–' },
      ]}
    />
  ) : (
    <GuidedEmpty
      title="Not embedded in dev builds"
      why={c.sbom.note || 'Release builds embed their SBOM; verify the released one with the steps below.'}
      action={docsAction('VERIFY.md', 'Read how to verify a release')}
    />
  )

const Dependencies = ({ c }: { c: Compliance }) => (
  <>
    <KeyValueList
      items={[
        { key: 'allowed licences', value: c.dependencies.licensesAllowed.join(', ') || '–' },
        { key: 'copyleft', value: c.dependencies.copyleft || '–' },
        { key: 'preference', value: c.dependencies.preference || '–' },
        { key: 'modules in this build', value: String(c.dependencies.modules) },
      ]}
    />
    {c.dependencies.direct.length > 0 ? (
      <Table>
        <thead>
          <tr>
            <th scope="col">Module</th>
            <th scope="col">Version</th>
          </tr>
        </thead>
        <tbody>
          {c.dependencies.direct.map((m) => (
            <tr key={m.path}>
              <td className="mono">{m.path}</td>
              <td className="mono">{m.version}</td>
            </tr>
          ))}
        </tbody>
      </Table>
    ) : null}
  </>
)

const Links = ({ c }: { c: Compliance }) => (
  <ul className="cp-list">
    {c.links.map((l) => (
      <li key={l.url}>
        <LinkButton href={l.url} external icon="external">
          {l.label}
        </LinkButton>
      </li>
    ))}
  </ul>
)

/** What this server was built from and the supply chain evidence a reviewer checks. */
export const CompliancePage = () => {
  const { data, isLoading, isError, error, refetch } = useComplianceQuery()
  return (
    <Page
      title="Compliance"
      subtitle="Build, provenance, SBOM and dependency policy of this server. Evidence to verify, not a certification."
      width="narrow"
    >
      {isLoading ? (
        <Cell title="Build">
          <Skeleton lines={6} />
        </Cell>
      ) : isError && isNotFound(error) ? (
        <NoAccess cell="Build" what="compliance information" need="Reading it" roles="admin or auditor" />
      ) : isError || !data ? (
        <Cell title="Build">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      ) : (
        <>
          <Cell
            id="compliance-build"
            title="Build"
            info="What produced the binary that answers you."
            data={data}
          >
            <Build c={data} />
          </Cell>
          <Cell
            id="compliance-sbom"
            title="SBOM"
            info="The component inventory embedded in the binary."
            data={data.sbom}
            scroll
          >
            <Sbom c={data} />
          </Cell>
          <Cell
            id="compliance-deps"
            title="Dependency policy"
            info="Licence and sourcing rules for every dependency."
            data={data.dependencies}
            scroll
          >
            <Dependencies c={data} />
          </Cell>
          <Cell
            id="compliance-verify"
            title="Verify and review"
            info="Steps to check a release and the review documents."
          >
            <Links c={data} />
          </Cell>
        </>
      )}
    </Page>
  )
}
