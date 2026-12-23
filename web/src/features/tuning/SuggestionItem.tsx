import { href } from '../../app/route'
import { CodeBlock, RepoName, RouteLink, Tip, Tooltip } from '../../ui'
import { OpenRow } from '../fleet/OpenRow'
import { Said } from '../fleet/Said'
import { effectsOf, figureColumns, figuresOf, placeOf, titleOf, type Scope, type Suggestion } from './report'

const asCode = (name: string): string => `\`${name}\``

const Effects = ({ s }: { s: Suggestion }) => (
  <span className="tn-effects">
    {effectsOf(s.saving).map((e) => (
      <span key={e.key} className={e.worse ? 'tn-effect is-worse' : 'tn-effect'}>
        {e.text}
      </span>
    ))}
  </span>
)

const Figures = ({ s }: { s: Suggestion }) => {
  const figures = figuresOf(s.saving)
  return (
    <span className="tn-figures mono">
      {figureColumns.map(({ key, name }) => {
        const figure = figures[key]
        return figure ? (
          <span key={key} className={figure.worse ? 'tn-figure is-worse' : 'tn-figure'}>
            {figure.text}
            <span className="tn-unit">{name.toLowerCase()}</span>
          </span>
        ) : (
          <span key={key} className="tn-figure is-none">
            –
          </span>
        )
      })}
    </span>
  )
}

/** The names of the figures of a change, over the list that shows them as columns. */
export const FigureHead = () => (
  <div className="tn-cols">
    <span>Change</span>
    <span className="tn-figures">
      {figureColumns.map(({ key, name, tip }) => (
        <Tip key={key} tip={tip}>
          {name}
        </Tip>
      ))}
    </span>
  </div>
)

const Body = ({ s, title }: { s: Suggestion; title: string }) => (
  <div className="open-row is-single">
    <dl className="open-said">
      {s.yaml ? (
        <>
          <dt>Change</dt>
          <dd>
            <CodeBlock code={s.yaml.trimEnd()} label={`YAML: ${title}`} />
          </dd>
        </>
      ) : null}
      {s.caution ? (
        <>
          <dt>Check first</dt>
          <dd>{s.caution}</dd>
        </>
      ) : null}
      <dt>Estimate</dt>
      <dd>{s.method}</dd>
      {s.edits.length > 0 ? (
        <dd>
          <RouteLink
            className="open-leave"
            to={href({ name: 'tuning', tab: 'what-if', only: s.repo, workflow: s.workflow, edits: s.edits })}
          >
            Try it in What if
          </RouteLink>
        </dd>
      ) : null}
    </dl>
  </div>
)

type SuggestionItemProps = { s: Suggestion; columns?: boolean; defaultOpen?: boolean; within?: Scope }

const EVERYWHERE: Scope = {}

/** One change worth making: what it is and what it gives, in `columns` under a `FigureHead` or in words, and, once opened, the YAML to paste, what to look out for and how the saving was estimated.
 * A list of one repository or workflow says so in `within`, and its rows leave that out. */
export const SuggestionItem = ({
  s,
  columns = false,
  defaultOpen = false,
  within = EVERYWHERE,
}: SuggestionItemProps) => {
  const title = titleOf(s)
  return (
    <OpenRow
      className="tn-item"
      context={href({ name: 'repo', repo: s.repo, tab: 'workflows', workflow: s.workflow })}
      defaultOpen={defaultOpen}
      head={
        <span className="tn-what">
          <span className="tn-title">
            <Said text={titleOf(s, asCode)} />
          </span>
          <Tooltip title={placeOf(s)} whenCut>
            {(bind) => (
              <span {...bind} className="tn-place clip">
                {within.repo ? null : (
                  <>
                    <RepoName repo={s.repo} /> ·{' '}
                  </>
                )}
                {[within.workflow ? '' : s.workflow, `${s.confidence} confidence`]
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            )}
          </Tooltip>
        </span>
      }
      figures={columns ? <Figures s={s} /> : <Effects s={s} />}
    >
      <Body s={s} title={title} />
    </OpenRow>
  )
}
