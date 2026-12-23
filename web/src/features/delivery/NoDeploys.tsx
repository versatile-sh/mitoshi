import { Button, Cell } from '../../ui'
import { useIdleRepos } from '../fleet/firstRead'
import { GuidedEmpty, NothingInRange, docsAction, useWidenAction } from '../onboarding/empty'
import { Evidence } from '../performance/Evidence'
import { deployMeaning, type Delivery, type RepoDelivery } from './delivery'
import { DeliveryRepos } from './DeliveryRepos'
import { DeployPicker, type Choose } from './DeployPicker'

const TITLE = 'What counts as a deploy'

const NONE = {
  title: 'No repository to count from',
  why: 'Delivery is counted from the deploys of the repositories that are followed.',
}

const Ways = ({
  report,
  personal,
  onChoose,
}: {
  report: RepoDelivery
  personal: boolean
  onChoose: Choose
}) => {
  const widen = useWidenAction()
  return (
    <div className="delivery-ways">
      {report.definition && widen?.kind === 'button' ? (
        <Button onClick={widen.onClick}>{widen.label}</Button>
      ) : null}
      {report.options.length > 0 ? (
        <DeployPicker report={report} personal={personal} onChoose={onChoose} />
      ) : null}
    </div>
  )
}

const One = (p: { report: RepoDelivery; personal: boolean; onChoose: Choose }) => {
  const { definition, options, unread } = p.report
  const hidden = unread && definition?.kind === 'environment'
  if (definition)
    return (
      <GuidedEmpty
        title={hidden ? 'The deployments could not be read' : 'No deploy in this range'}
        why={`${deployMeaning(definition)} ${hidden ? 'The token may not read them. Choose a workflow or a branch instead, or let the token read deployments.' : 'None finished in the selected time.'}`}
        action={{ kind: 'form', form: <Ways {...p} /> }}
      />
    )
  if (options.length > 0)
    return (
      <GuidedEmpty
        title="Choose what ships this repository"
        why={`${unread ? 'The token may not read its GitHub deployments.' : 'It has no GitHub deployment.'} Name the workflow or the branch that deploys it, and the figures are counted from its runs.`}
        action={{ kind: 'form', form: <Ways {...p} /> }}
      />
    )
  return (
    <GuidedEmpty
      title="Nothing here can count as a deploy"
      why={`A deploy is a GitHub deployment, a run of a workflow or a push to a branch. ${unread ? 'The token may not read the deployments, and nothing else was found' : 'None was found'} in the time that was read.`}
      action={docsAction('guide/29-delivery.md', 'What can be a deploy')}
    />
  )
}

export type NoDeploysProps = {
  data: Delivery
  report: RepoDelivery | undefined
  personal: boolean
  lines: readonly string[]
  onChoose: Choose
}

/** The page while no deploy was measured: what to do about it, and the place to do it for each repository. */
export const NoDeploys = ({ data, report, personal, lines, onChoose }: NoDeploysProps) => {
  const idle = useIdleRepos()
  const named = data.repositories.some((r) => r.definition !== null)
  return (
    <Cell
      id="delivery-none"
      title={TITLE}
      size="fill"
      info="Every figure of this page is counted from this: a GitHub deployment, a run of a workflow or a push to a branch."
      data={data.repositories}
    >
      {report ? (
        <One report={report} personal={personal} onChoose={onChoose} />
      ) : data.repositories.length === 0 && idle ? (
        <NothingInRange {...NONE} />
      ) : data.repositories.length === 0 ? (
        <GuidedEmpty {...NONE} action={docsAction('guide/29-delivery.md', 'What can be a deploy')} />
      ) : (
        <div className="pf-slot">
          <p className="delivery-lead">
            {named
              ? 'No deploy finished in this range. Widen it, or choose for each repository the workflow that ships it.'
              : 'Choose for each repository the workflow that ships it. Then this page counts how often it deploys, how long a change takes to get there and how often a deploy fails.'}
          </p>
          <DeliveryRepos data={data} figures={false} onChoose={onChoose} />
          <Evidence lines={lines} />
        </div>
      )}
    </Cell>
  )
}
