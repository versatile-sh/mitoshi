import { useId, useState, type ReactNode } from 'react'
import type { RunKey } from '../../api/api'
import { useAddressShown, type TestsFocus } from '../../app/route'
import { plural } from '../../lib/format'
import { MOTION } from '../../lib/motion'
import {
  Badge,
  Button,
  Cell,
  Collapse,
  ErrorState,
  MultiSelect,
  Note,
  SearchField,
  Skeleton,
  Tip,
  Tooltip,
  useLinger,
} from '../../ui'
import type { E2EReport } from '../e2e/types'
import { docsAction, GuidedEmpty } from '../onboarding/empty'
import { Caret } from '../run/Caret'
import { markLabel, severityOf, shareOf, shareText, splitView, stateOf, type Mark, type Move } from './derive'
import type { Asked } from './interfaceApi'
import type { ChangeState, Count, Severity } from './types'

/** What both views about the interface get from the Tests tab: `link` is the address of a focus of the tab, which stays on the view unless the focus names another source. */
export type SurfaceProps = {
  run: RunKey
  report: E2EReport | undefined
  focus: TestsFocus
  onFocus: (next: TestsFocus) => void
  link: (focus: TestsFocus) => string
}

/** The page of the guide about both views. */
export const setUpInterface = docsAction('guide/28-interface-and-accessibility.md', 'Read how to set it up')

/** The box that stands for a control on the map, which is its mark in every list too: filled when a test used it, dashed when none did. */
export const MarkKey = ({ mark }: { mark: Mark }) => (
  <Tooltip title={markLabel[mark]}>
    {({ onPointerEnter, onPointerLeave }) => (
      <span
        className={`ui-key is-${mark}`}
        role="img"
        aria-label={markLabel[mark]}
        onPointerEnter={onPointerEnter}
        onPointerLeave={onPointerLeave}
      />
    )}
  </Tooltip>
)

export const SeverityMark = ({ severity }: { severity: Severity | null }) => {
  const { label, tone } = severityOf(severity)
  return <Badge tone={tone}>{label}</Badge>
}

/** Says if something is new against the base; absent when there is nothing to compare with. */
export const StateMark = ({ state }: { state: ChangeState | null }) => {
  const look = stateOf(state)
  return look ? (
    <Badge tone={look.tone} title={look.tip}>
      {look.label}
    </Badge>
  ) : null
}

const SHORT_PATH = 8

/** The address of a view on one line. One that is too long loses its middle, because its end is what tells it from the others. */
export const ViewName = ({ view }: { view: string }) => {
  const [path, end] = splitView(view)
  return (
    <span className="ui-address">
      <span className={path.length > SHORT_PATH ? 'is-path' : 'is-short'}>{path}</span>
      <span>{end}</span>
    </span>
  )
}

/** The tooltip of a row: its whole name, and under it what else is known. */
export const tipOf = (title: string, meta: string) => (
  <span className="ln-tip">
    <span>{title}</span>
    <span className="ln-tip-meta">{meta}</span>
  </span>
)

/** The used part of some controls as a bar with its share, and beside it the count or, when there is one, how far the share moved. */
export const Usage = ({ count, move }: { count: Count; move?: Move | null }) => {
  const share = shareOf(count)
  return (
    <span className="ui-usage">
      <span className="ui-usage-track" aria-hidden>
        <span style={{ ['--fill' as string]: (share ?? 0) / 100 }} />
      </span>
      <span className="mono">{shareText(share)}</span>
      <span className="ln-quiet clip">
        {move ? `${move.way} ${move.text}` : `${count.used} of ${count.controls}`}
      </span>
    </span>
  )
}

const NOTED = 2

/** What may be missing in the answers of a run, two sentences spelled out and the rest in a tooltip. */
export const Doubts = ({ said }: { said: readonly string[] }) => {
  const rest = said.slice(NOTED)
  if (said.length === 0) return null
  return (
    <Note icon="alert" tone="warn">
      {said.slice(0, NOTED).join(' ')}{' '}
      {rest.length > 0 ? (
        <Tip tip={<span className="e2e-tip-text">{rest.join('\n')}</span>}>
          <span className="e2e-na">{plural(rest.length, 'more note')}</span>
        </Tip>
      ) : null}
    </Note>
  )
}

/** The panel of an answer that is not here: a wait, also while the server reads the files of the run, or what went wrong. */
export const Unanswered = ({ asked, title }: { asked: Asked<unknown>; title: string }) => {
  const failed = asked.isError && !asked.reading
  return (
    <Cell title={title} size="fill" body="list">
      {failed ? (
        <ErrorState error={asked.error} onRetry={() => void asked.refetch()} />
      ) : (
        <div className="e2e-wait">
          {asked.reading ? (
            <Note icon="clock">
              Reading what the tests of this run left about the interface. This page checks again by itself.
            </Note>
          ) : null}
          <Skeleton lines={8} />
        </div>
      )}
    </Cell>
  )
}

/** The panel of a run without the files that a view needs, with the way to get them. */
export const NothingLeft = ({ title, why, headline }: { title: string; headline: string; why: string }) => (
  <Cell title={title} size="fill" body="list">
    <GuidedEmpty title={headline} why={why} action={setUpInterface} />
  </Cell>
)

export type FacetKey = 'state' | 'kind' | 'place' | 'severity' | 'rule'

export type Facet = {
  key: FacetKey
  label: string
  options: readonly string[]
  labels?: Readonly<Record<string, string>>
}

const cleared = ({ q: _q, state: _s, kind: _k, place: _p, severity: _v, rule: _r, ...rest }: TestsFocus) =>
  rest

export const isNarrowed = (f: TestsFocus): boolean =>
  Boolean(f.q || f.state?.length || f.kind?.length || f.place?.length || f.severity?.length || f.rule?.length)

export type FilterBarProps = {
  facets: readonly Facet[]
  search: string
  focus: TestsFocus
  onFocus: (next: TestsFocus) => void
}

/** The filters of a list in one row, each kept in the address; a filter with one choice is left out unless it is set. */
export const FilterBar = ({ facets, search, focus, onFocus }: FilterBarProps) => {
  const shown = useAddressShown()
  const [text, setText] = useState(focus.q ?? '')
  if (shown && (focus.q ?? '') !== text) setText(focus.q ?? '')
  return (
    <div className="e2e-filters" role="group" aria-label="Filters">
      {facets
        .filter((f) => f.options.length > 1 || focus[f.key]?.length)
        .map(({ key, label, options, labels }) => (
          <MultiSelect
            key={key}
            label={label}
            options={[...options]}
            {...(labels ? { labels } : {})}
            value={focus[key] ?? []}
            onChange={(value) => onFocus({ ...focus, [key]: value })}
          />
        ))}
      <SearchField
        label={search}
        placeholder={search}
        value={text}
        onChange={(q) => {
          setText(q)
          onFocus({ ...focus, q })
        }}
      />
      {isNarrowed(focus) ? (
        <Button
          variant="ghost"
          icon="x"
          onClick={() => {
            setText('')
            onFocus(cleared(focus))
          }}
        >
          Clear
        </Button>
      ) : null}
    </div>
  )
}

/** What a list says when its filters leave nothing, with the way back. */
export const NoMatch = ({
  what,
  focus,
  onFocus,
}: {
  what: string
  focus: TestsFocus
  onFocus: (next: TestsFocus) => void
}) => (
  <div className="empty">
    <p className="empty-title">No {what} matches these filters</p>
    <div className="empty-body">
      <Button variant="secondary" onClick={() => onFocus(cleared(focus))}>
        Clear filters
      </Button>
    </div>
  </div>
)

export type FoldProps = {
  open: boolean
  onToggle: () => void
  head: ReactNode
  anchor?: string
  children: ReactNode
}

/** One row of a list that opens in place, with everything about it under its line. */
export const Fold = ({ open, onToggle, head, anchor, children }: FoldProps) => {
  const id = useId()
  const shown = useLinger(open, MOTION.out)
  return (
    <li className={open ? 'ui-fold is-open' : 'ui-fold'} {...(anchor ? { id: anchor } : {})}>
      <button
        type="button"
        className="ui-fold-head"
        aria-expanded={open}
        aria-controls={id}
        onClick={onToggle}
      >
        <Caret open={open} />
        {head}
      </button>
      <Collapse open={open} id={id}>
        {shown ? <div className="ui-fold-body">{children}</div> : null}
      </Collapse>
    </li>
  )
}
