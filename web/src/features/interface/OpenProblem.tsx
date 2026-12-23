import { count, plural } from '../../lib/format'
import { Icon, RouteLink } from '../../ui'
import { OpenHead } from '../e2e/OpenHead'
import { criterionText, elementText, viewTitle, type RuleTexts } from './derive'
import { SeverityMark, StateMark } from './parts'
import type { AccessProblem } from './types'

const FEW_VIEWS = 20

/** The address of a view on its map, with a control picked out; null when there is no map of it. */
export type MapOf = (view: string, control: string) => string | null

type OpenProblemProps = {
  problem: AccessProblem
  rule: RuleTexts
  canRead: boolean
  mapOf: MapOf
  onClose?: (() => void) | undefined
}

/** The views that have a problem, each leading to its map where there is one. */
export const ProblemViews = ({ problem: p, mapOf }: Pick<OpenProblemProps, 'problem' | 'mapOf'>) => {
  const shown = p.places.slice(0, FEW_VIEWS)
  const left = p.places.length - shown.length
  return (
    <section className="ui-block">
      <h3 className="ui-block-title">On {plural(p.places.length, 'view')}</h3>
      <ul className="ui-tests">
        {shown.map((at) => {
          const to = mapOf(at.view, at.control)
          return (
            <li key={at.view} className="is-line">
              {to ? (
                <RouteLink className="row-link" to={to}>
                  {viewTitle(at.view)}
                </RouteLink>
              ) : (
                <span>{viewTitle(at.view)}</span>
              )}
              <span className="clip mono ln-quiet">{at.view}</span>
              {p.places.length > 1 && at.state !== p.state ? <StateMark state={at.state} /> : null}
            </li>
          )
        })}
      </ul>
      {left > 0 ? <p className="muted">and {plural(left, 'more view')}</p> : null}
    </section>
  )
}

type Fact = [name: string, value: string]

const elementFacts = (p: AccessProblem): Fact[] => [
  ['Selector', p.selector],
  ['Times on a view', p.count > 1 ? `up to ${count(p.count)}` : ''],
]

const ruleFacts = (p: AccessProblem, rule: RuleTexts): Fact[] => [
  ['Success criteria', rule.wcag.map(criterionText).join(', ')],
  ['Rule', [p.rule, p.tool].filter(Boolean).join(', ')],
]

const Facts = ({ facts }: { facts: Fact[] }) => {
  const known = facts.filter(([, value]) => value)
  return known.length > 0 ? (
    <dl className="ui-facts">
      {known.map(([name, value]) => (
        <div key={name}>
          <dt>{name}</dt>
          <dd className={name === 'Selector' ? 'mono' : ''}>{value}</dd>
        </div>
      ))}
    </dl>
  ) : null
}

const Said = ({ problem: p, canRead }: Pick<OpenProblemProps, 'problem' | 'canRead'>) =>
  p.message ? (
    <p className="ui-said">{p.message}</p>
  ) : (
    <p className="muted">
      {canRead
        ? 'Nothing about this element.'
        : 'What it said about this element needs the export permission.'}
    </p>
  )

/** The way to the text of the tool about a rule; nothing when the tool gave none. */
export const HowToFix = ({ href }: { href: string }) =>
  href ? (
    <a className="ui-out goes" href={href} target="_blank" rel="noreferrer">
      How to fix it <Icon name="external" size={12} />
      <span className="visually-hidden"> (opens in a new tab)</span>
    </a>
  ) : null

/** What is known of one element with a problem, under the rule that found it: what the tool said, where it is and the views that have it. */
export const ElementFacts = ({
  problem,
  canRead,
  mapOf,
}: Pick<OpenProblemProps, 'problem' | 'canRead' | 'mapOf'>) => (
  <>
    <Said problem={problem} canRead={canRead} />
    <Facts facts={elementFacts(problem)} />
    <ProblemViews problem={problem} mapOf={mapOf} />
  </>
)

/** One accessibility problem, beside the list it is in: what the tool said about the element, how to fix it and the views that have it. */
export const OpenProblem = ({ problem: p, rule, canRead, mapOf, onClose }: OpenProblemProps) => (
  <div className="e2e-one">
    <OpenHead
      name={<h2 className="e2e-title">{rule.title}</h2>}
      marks={
        <>
          <SeverityMark severity={p.severity} />
          <StateMark state={p.state} />
        </>
      }
      place={elementText(p)}
      closeLabel="Close the problem"
      onClose={onClose}
    />
    <div className="e2e-one-body">
      <div className="ui-problem">
        <section className="ui-block">
          <h3 className="ui-block-title">What the tool said</h3>
          <Said problem={p} canRead={canRead} />
          <HowToFix href={rule.help_url} />
        </section>
        <Facts facts={[...elementFacts(p), ...ruleFacts(p, rule)]} />
        <ProblemViews problem={p} mapOf={mapOf} />
      </div>
    </div>
  </div>
)
