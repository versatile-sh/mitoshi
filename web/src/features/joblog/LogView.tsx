import { useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { runHref, type LogFocus, type RunFocus } from '../../app/route'
import { useClipboard } from '../../lib/clipboard'
import { Icon } from '../../ui'
import type { Annotation } from '../diagnosis/types'
import { linesLabel } from '../logs/derive'
import { useFrameSize } from './frameSize'
import {
  anchorNotes,
  breaksOf,
  buildRows,
  marksOf,
  nextIn,
  noteText,
  offsetsOf,
  partsOf,
  rowAt,
  scrollFor,
  searchLines,
  seenAt,
  type Hold,
  type Metrics,
} from './layout'
import { LogBar } from './LogBar'
import { openByDefault } from './openSections'
import { errorsIn, failuresOf, indexOfLine } from './parse'
import { StepHead } from './StepHead'
import type { ParsedLog } from './types'
import './logs.css'

const GUTTER_MIN_DIGITS = 4
const OVERSCAN = 400
const STEP = 200
const NEAR_END = 48

const near = (y: number): number => Math.floor(y / STEP) * STEP

const matchesIn = (text: string, needle: string): [number, number][] => {
  const out: [number, number][] = []
  if (needle.length < 2) return out
  const low = text.toLowerCase()
  for (let at = low.indexOf(needle); at >= 0; at = low.indexOf(needle, at + needle.length))
    out.push([at, at + needle.length])
  return out
}

const written = (text: string, breaks: readonly number[], needle: string): ReactNode => {
  const marks = matchesIn(text, needle)
  if (breaks.length === 0 && marks.length === 0) return text || ' '
  const cuts = [...new Set([0, ...breaks, ...marks.flat(), text.length])].toSorted((a, b) => a - b)
  const turns = new Set(breaks)
  return cuts.slice(0, -1).map((from, i) => {
    const piece = text.slice(from, cuts[i + 1])
    const marked = marks.some(([a, b]) => from >= a && from < b)
    return (
      <span key={from}>
        {turns.has(from) ? <wbr /> : null}
        {marked ? <mark>{piece}</mark> : piece}
      </span>
    )
  })
}

export type LogLink = Pick<RunFocus, 'tab' | 'pane' | 'open'>

export type LogViewProps = {
  parsed: ParsedLog
  annotations: Annotation[]
  failureLines: number[]
  runKey: { repo: string; id: number; attempt: number }
  jobId: number
  focus: LogFocus
  link: LogLink
  running: boolean
  compact?: boolean
}

/** The log of a job, one head per step; `compact` is one step alone, without heads. It opens at the line in `focus`, else at the first failure. */
export const LogView = ({
  parsed,
  annotations,
  failureLines,
  runKey,
  jobId,
  focus,
  link,
  running,
  compact = false,
}: LogViewProps) => {
  const scroller = useRef<HTMLDivElement>(null)
  const { lines, sections } = parsed
  const size = useFrameSize(scroller, compact ? 'step' : (link.tab ?? 'jobs'))
  const scrolled = useRef(0)
  const [top, setTop] = useState(0)
  const [hold, setHold] = useState<Hold | 'start' | null>('start')
  const [wrap, setWrap] = useState(true)
  const [query, setQuery] = useState('')
  const [copied, copy] = useClipboard()

  const failures = useMemo(() => failuresOf(lines, failureLines), [lines, failureLines])
  const failing = useMemo(() => new Set(failures), [failures])
  const { anchored, loose } = useMemo(() => anchorNotes(lines, annotations), [lines, annotations])
  const defaults = useMemo(
    () =>
      openByDefault(sections, new Set([...failures, ...anchored.keys()].map((i) => lines[i]?.section ?? -1))),
    [failures, anchored, lines, sections],
  )

  const asked = useMemo(() => {
    if (focus.line && lines.length > 0) return indexOfLine(lines, focus.line)
    const step = focus.step ? sections.find((s) => s.step?.number === focus.step) : undefined
    if (!step) return -1
    return failures.find((i) => i >= step.from && i < step.to) ?? step.from
  }, [focus.line, focus.step, lines, sections, failures])
  const start = asked >= 0 ? asked : running ? -1 : (failures[0] ?? -1)
  const [chosen, setChosen] = useState<number | null>(null)
  const here = chosen ?? (focus.line || failures.includes(start) ? start : -1)
  const [follow, setFollow] = useState(running && asked < 0)
  const [open, setOpen] = useState<Record<number, boolean>>(() => {
    const section = lines[asked]?.section
    return section === undefined ? {} : { [section]: true }
  })
  const isOpen = (s: number): boolean => open[s] ?? defaults[s] ?? false

  const built = useMemo(
    () =>
      buildRows({
        parsed,
        isOpen: (s) => open[s] ?? defaults[s] ?? false,
        heads: !compact,
        anchored,
        loose,
      }),
    [parsed, open, defaults, anchored, loose, compact],
  )

  const digits = Math.max(GUTTER_MIN_DIGITS, String(lines.at(-1)?.n ?? 1).length)
  const charW = size.fontPx * 0.6
  const gutterW = digits * charW + size.rem * 1.75
  const cpl = size.w === 0 ? 100_000 : Math.max(16, Math.floor((size.w - gutterW - size.rem) / charW))
  const metrics: Metrics = useMemo(
    () => ({ cpl, lineH: size.lineH, headH: size.rem * 2, wrap }),
    [cpl, size.lineH, size.rem, wrap],
  )
  const offsets = useMemo(() => offsetsOf(built.rows, lines, metrics), [built.rows, lines, metrics])
  const total = offsets[built.rows.length] ?? 0
  const end = Math.max(0, Math.round(total - size.h))
  const held = hold === 'start' ? (start < 0 ? null : { line: start }) : hold
  const at = size.w === 0 ? null : follow ? end : held ? scrollFor(held, built, offsets, lines, size.h) : null
  const longest = useMemo(
    () => (wrap ? 0 : lines.reduce((most, l) => Math.max(most, l.text.length), 0)),
    [lines, wrap],
  )

  const hits = useMemo(() => searchLines(lines, query), [lines, query])
  const hitSet = useMemo(() => new Set(hits), [hits])
  const needle = query.trim().toLowerCase()
  const errors = useMemo(() => errorsIn(sections, lines), [sections, lines])

  const failMarks = useMemo(() => marksOf(failures, built, offsets, lines), [failures, built, offsets, lines])
  const hitMarks = useMemo(() => marksOf(hits, built, offsets, lines), [hits, built, offsets, lines])

  useLayoutEffect(
    function holdThePlace() {
      if (!scroller.current || at === null || at === scrolled.current) return
      scroller.current.scrollTop = at
      scrolled.current = at
    },
    [at],
  )

  const stay = (what: Hold | null = seenAt(built, offsets, scrolled.current)) => {
    setHold(what)
    setTop(near(scrolled.current))
  }
  const goTo = (idx: number) => {
    const line = lines[idx]
    if (!line) return
    setHold({ line: idx })
    setChosen(idx)
    setFollow(false)
    setOpen((o) => ({ ...o, [line.section]: true }))
  }
  const toggle = (section: number) => {
    const head = offsets[built.rowOfSection[section] ?? 0] ?? 0
    stay({ section, y: Math.max(0, head - scrolled.current) })
    setFollow(false)
    setOpen((o) => ({ ...o, [section]: !isOpen(section) }))
  }
  const find = (text: string) => {
    setQuery(text)
    const all = searchLines(lines, text)
    const hit = all.find((i) => i >= here) ?? all[0]
    if (hit !== undefined) goTo(hit)
  }

  const allOpen = sections.every((s) => isOpen(s.index))
  const placeOf = (section: number, line?: number): string => {
    const step = sections[section]?.step?.number
    return runHref(runKey, { ...link, job: jobId, ...(step ? { step } : {}), ...(line ? { line } : {}) })
  }
  const hashOf = (idx: number): string | undefined => {
    const line = lines[idx]
    return line && placeOf(line.section, line.n)
  }
  const linkTo = (idx: number): string => `${location.origin}${location.pathname}${hashOf(idx) ?? ''}`

  const onScroll = () => {
    const y = scroller.current?.scrollTop ?? 0
    scrolled.current = y
    if (at !== null && Math.abs(at - y) < (follow ? NEAR_END : 1)) return
    setFollow(false)
    setHold(null)
    setTop(near(y))
  }

  const scrolls = total > size.h

  const renderRow = (i: number, from: number): ReactNode => {
    const row = built.rows[i]
    if (!row || row.kind === 'head' || row.kind === 'gap') return null
    const y = (offsets[i] ?? 0) - from
    const style: CSSProperties = {
      transform: `translateY(${y}px)`,
      blockSize: `${(offsets[i + 1] ?? 0) - (offsets[i] ?? 0)}px`,
    }
    if (row.kind === 'note') {
      const text = noteText(row.note)
      return (
        <div
          key={`n${i}`}
          className={`log-row log-note is-${row.note.level}`}
          style={style}
          data-context={hashOf(row.idx)}
        >
          <span className="log-num">
            <Icon name="alert" size={12} label={row.note.level} />
          </span>
          <span className="log-text">{written(text, wrap ? breaksOf(text, metrics.cpl) : [], '')}</span>
        </div>
      )
    }
    const line = lines[row.idx]
    if (!line) return null
    const cls = [
      'log-row',
      `lvl-${line.level}`,
      failing.has(row.idx) || line.failing ? 'is-failing' : '',
      row.idx === here ? 'is-here' : '',
    ]
    return (
      <div
        key={`l${row.idx}`}
        className={cls.filter(Boolean).join(' ')}
        style={style}
        data-context={hashOf(row.idx)}
      >
        <button
          type="button"
          className="log-num"
          aria-label={`Copy the link to line ${line.n}`}
          title="Copy the link to this line"
          onClick={() => {
            setChosen(row.idx)
            void copy(linkTo(row.idx))
          }}
        >
          {line.n}
        </button>
        <span className="log-text">
          {written(
            line.text,
            wrap ? breaksOf(line.text, metrics.cpl) : [],
            hitSet.has(row.idx) ? needle : '',
          )}
        </span>
      </div>
    )
  }

  const shown = at === null ? top : near(at)
  const first = rowAt(offsets, Math.max(0, shown - OVERSCAN))
  const last = rowAt(offsets, shown + STEP + size.h + OVERSCAN) + 1
  const parts = partsOf(built, lines, first, last)

  return (
    <div className={compact ? 'logs is-compact' : 'logs'}>
      <LogBar
        query={query}
        onQuery={find}
        hits={hits.length}
        hit={hits.indexOf(here) + 1}
        onHit={(dir) => goTo(nextIn(hits, here, dir))}
        failures={failures.length}
        failure={failures.findLastIndex((i) => i <= here) + 1}
        onFailure={() => goTo(nextIn(failures, here, 1))}
        copied={copied}
        follow={
          running
            ? {
                on: follow,
                toggle: () => {
                  stay()
                  setFollow(!follow)
                },
              }
            : undefined
        }
        wrap={
          compact
            ? undefined
            : {
                on: wrap,
                toggle: () => {
                  stay()
                  setWrap(!wrap)
                },
              }
        }
        all={
          compact || sections.length < 2
            ? undefined
            : {
                open: allOpen,
                toggle: () => {
                  stay()
                  setOpen(Object.fromEntries(sections.map((s) => [s.index, !allOpen])))
                },
              }
        }
      />
      <div className="log-frame">
        <div
          ref={scroller}
          className={wrap ? 'log-scroll' : 'log-scroll is-nowrap'}
          style={{ ['--log-digits' as string]: digits, ['--log-width' as string]: `${size.w}px` }}
          tabIndex={0}
          role="region"
          aria-label={`Log, ${linesLabel(lines.length)}`}
          onScroll={onScroll}
        >
          <div
            className="log-spacer"
            style={{
              blockSize: `${total}px`,
              ...(longest > 0 ? { inlineSize: `max(100%, ${gutterW + size.rem + longest * charW}px)` } : {}),
            }}
          >
            {parts.map(({ section, rows }) => {
              const s = sections[section]
              const from = s ? (offsets[built.rowOfSection[section] ?? 0] ?? 0) : 0
              const after = s ? built.rowOfSection[section + 1] : built.rowOfSection[0]
              const to = after === undefined ? total : (offsets[after] ?? total)
              return (
                <div
                  key={section}
                  className="log-part"
                  style={{ insetBlockStart: `${from}px`, blockSize: `${to - from}px` }}
                >
                  {s && !compact ? (
                    <StepHead
                      section={s}
                      place={s.step ? placeOf(section) : undefined}
                      errors={errors[section] ?? 0}
                      open={isOpen(section)}
                      onToggle={() => toggle(section)}
                    />
                  ) : null}
                  {rows.map((i) => renderRow(i, from))}
                </div>
              )
            })}
          </div>
        </div>
        {scrolls ? (
          <div className="log-marks" aria-hidden>
            {hitMarks.map((y) => (
              <span key={`m${y}`} className="log-mark is-hit" style={{ insetBlockStart: `${y}%` }} />
            ))}
            {failMarks.map((y) => (
              <span key={`f${y}`} className="log-mark is-fail" style={{ insetBlockStart: `${y}%` }} />
            ))}
          </div>
        ) : null}
      </div>
    </div>
  )
}
