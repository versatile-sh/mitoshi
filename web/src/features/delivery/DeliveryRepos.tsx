import { href } from '../../app/route'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { plural } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import { inOrg } from '../../lib/workspace'
import { ClipLink, RepoName, Table, Td, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Missing } from '../performance/Missing'
import { useActiveOrg, useAllRepos } from '../workspace/org'
import { deployMeaning, deployName, pendingOf, readings, type Delivery, type RepoDelivery } from './delivery'
import { DeployPicker, type Choose } from './DeployPicker'

const NAMED = 3

type FigureProps = { label: string; unit?: string; value: string | null }

const Figure = ({ label, unit, value }: FigureProps) => (
  <Td className={value === null ? 'col-num mono is-none' : 'col-num mono'} label={label} unit={unit}>
    {value ?? <Missing />}
  </Td>
)

const repoKey = (r: RepoDelivery): string => r.repo

const CountedFrom = ({ r, onChoose }: { r: RepoDelivery; onChoose: Choose }) =>
  r.definition ? (
    <ClipText tip={deployMeaning(r.definition)}>{deployName(r.definition)}</ClipText>
  ) : r.options.length > 0 ? (
    <DeployPicker report={r} personal={false} onChoose={onChoose} />
  ) : (
    <ClipText
      className="muted"
      tip="A deploy is a GitHub deployment, a run of a workflow or a push to a branch, and none was found here."
    >
      Nothing found
    </ClipText>
  )

/** The repositories GitHub has not answered for yet, in words; null when every one was read. */
const useUnread = (data: Delivery): string | null => {
  const all = inOrg(useAllRepos(), useActiveOrg())
  const left = pendingOf(data)
  if (left === 0) return null
  const known = new Set(data.repositories.map((r) => r.repo))
  const names = all.filter((r) => !known.has(r)).map(nameOf)
  if (names.length === 0 || names.length > left)
    return `${plural(left, 'repository', 'repositories')} still being read`
  const more = names.length - NAMED
  return `${names.slice(0, NAMED).join(', ')}${more > 0 ? ` and ${more} more` : ''} still being read`
}

type DeliveryReposProps = { data: Delivery; figures: boolean; onChoose: Choose }

/** What counts as a deploy of each repository and, with `figures`, what was measured from it. The ones still being read have a line of their own at the end. */
export const DeliveryRepos = ({ data, figures, onChoose }: DeliveryReposProps) => {
  const { rows, waiting } = useFirstRows(data.repositories, repoKey)
  const unread = useUnread(data)
  return (
    <Table
      label="Delivery by repository"
      className={figures ? 'delivery-repos' : 'delivery-repos is-bare'}
      density="tight"
      sticky
      stack="lines"
    >
      <thead>
        <tr>
          <th scope="col">Repository</th>
          <th scope="col">A deploy is</th>
          {figures ? (
            <>
              <Th num>Deploys</Th>
              <Th num>Lead time</Th>
              <Th num>Failed</Th>
              <Th num>Restored in</Th>
            </>
          ) : null}
        </tr>
      </thead>
      <tbody style={roomFor(waiting)}>
        {rows.map((r) => {
          const f = readings(r.now, null)
          return (
            <tr key={r.repo}>
              <Td className="col-main">
                <ClipLink
                  className="dt-name row-link"
                  to={href({ name: 'delivery', only: r.repo })}
                  tip={r.repo}
                >
                  <RepoName repo={r.repo} />
                </ClipLink>
              </Td>
              <Td className="col-text col-lead" label="A deploy is">
                <CountedFrom r={r} onChoose={onChoose} />
              </Td>
              {figures && r.definition ? (
                <>
                  <Figure label="Deploys" value={f.deploys.value} />
                  <Figure label="Lead time" unit="lead time" value={f.lead.value} />
                  <Figure label="Failed" unit="failed" value={f.failures.value} />
                  <Figure label="Restored in" unit="to restore" value={f.restore.value} />
                </>
              ) : null}
            </tr>
          )
        })}
        {unread ? (
          <tr>
            <Td className="col-main delivery-unread">
              <span className="muted" role="status">
                {unread}
              </span>
            </Td>
          </tr>
        ) : null}
      </tbody>
    </Table>
  )
}
