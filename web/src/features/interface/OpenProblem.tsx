import { plural } from '../../lib/format'
import { Icon, RouteLink } from '../../ui'
import { OpenHead } from '../e2e/OpenHead'
import { criterionText, elementText, viewTitle, type RuleTexts } from './derive'
import { SeverityMark, StateMark } from './parts'
import type { AccessProblem } from './types'

const FEW_VIEWS = 20

type OpenProblemProps = {
  problem: AccessProblem
  rule: RuleTexts
  canRead: boolean
  mapOf: (view: string, control: string) => string | null
  onClose?: (() => void) | undefined
}

const Views = ({ problem: p, mapOf }: Pick<OpenProblemProps, 'problem' | 'mapOf'>) => {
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

const factsOf = (p: AccessProblem, rule: RuleTexts): [string, string][] => [
  ['Selector', p.selector],
  ['Success criteria', rule.wcag.map(criterionText).join(', ')],
  ['Rule', [p.rule, p.tool].filter(Boolean).join(', ')],
  ['Times on a view', p.count > 1 ? `up to ${p.count}` : ''],
]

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
          {p.message ? (
            <p className="ui-said">{p.message}</p>
          ) : (
            <p className="muted">
              {canRead
                ? 'Nothing about this element.'
                : 'What it said about this element needs the export permission.'}
            </p>
          )}
          {rule.help_url ? (
            <a className="ui-out goes" href={rule.help_url} target="_blank" rel="noreferrer">
              How to fix it <Icon name="external" size={12} />
              <span className="visually-hidden"> (opens in a new tab)</span>
            </a>
          ) : null}
        </section>
        <dl className="ui-facts">
          {factsOf(p, rule)
            .filter(([, value]) => value)
            .map(([key, value]) => (
              <div key={key}>
                <dt>{key}</dt>
                <dd className={key === 'Selector' ? 'mono' : ''}>{value}</dd>
              </div>
            ))}
        </dl>
        <Views problem={p} mapOf={mapOf} />
      </div>
    </div>
  </div>
)
