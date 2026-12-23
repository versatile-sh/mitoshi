import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from 'react'
import { runHref, type LogFocus, type RunFocus } from '../../app/route'
import { useClipboard } from '../../lib/clipboard'
import { Icon } from '../../ui'
import type { Annotation } from '../diagnosis/types'
import { linesLabel } from '../logs/derive'
import {
  anchorNotes,
  breaksOf,
  bucketed,
  buildRows,
  nextIn,
  noteText,
  offsetsOf,
  partsOf,
  rowAt,
  searchLines,
  type Metrics,
} from './layout'
import { LogBar } from './LogBar'
import { openByDefault } from './openSections'
import { failuresOf, indexOfLine } from './parse'
import { StepHead } from './StepHead'
import type { ParsedLog } from './types'
import './logs.css'

const GUTTER_MIN_DIGITS = 4
const OVERSCAN = 400

type Size = { w: number; h: number; fontPx: number; lineH: number; rem: number }

const initialSize: Size = { w: 0, h: 560, fontPx: 12, lineH: 20, rem: 16 }

const same = (a: Size, b: Size): boolean =>
  a.w === b.w && a.h === b.h && a.fontPx === b.fontPx && a.lineH === b.lineH && a.rem === b.rem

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
  const [size, setSize] = useState<Size>(initialSize)
  const [top, setTop] = useState(0)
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
  const jump = useRef(-1)
  const placed = useRef(false)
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
  const metrics: Metrics = useMemo(
    () => ({
      cpl: size.w === 0 ? 100_000 : Math.max(16, Math.floor((size.w - gutterW - size.rem) / charW)),
      lineH: size.lineH,
      headH: size.rem * 2,
      wrap,
    }),
    [size, gutterW, charW, wrap],
  )
  const offsets = useMemo(() => offsetsOf(built.rows, lines, metrics), [built.rows, lines, metrics])
  const total = offsets[built.rows.length] ?? 0
  const longest = useMemo(
    () => (wrap ? 0 : lines.reduce((most, l) => Math.max(most, l.text.length), 0)),
    [lines, wrap],
  )

  const hits = useMemo(() => searchLines(lines, query), [lines, query])
  const hitSet = useMemo(() => new Set(hits), [hits])
  const needle = query.trim().toLowerCase()
  const errors = useMemo(
    () => sections.map((s) => lines.slice(s.from, s.to).filter((l) => l.level === 'error').length),
    [sections, lines],
  )

  useLayoutEffect(function measureTheFrame() {
    const el = scroller.current
    if (!el) return undefined
    const measure = () => {
      const cs = getComputedStyle(el)
      const now: Size = {
        w: el.clientWidth,
        h: el.clientHeight,
        fontPx: parseFloat(cs.fontSize) || 12,
        lineH: parseFloat(cs.lineHeight) || 20,
        rem: parseFloat(getComputedStyle(document.documentElement).fontSize) || 16,
      }
      setSize((was) => (same(was, now) ? was : now))
    }
    measure()
    const watch = new ResizeObserver(measure)
    watch.observe(el)
    return () => watch.disconnect()
  }, [])

  useLayoutEffect(
    function showTheLineAskedFor() {
      const el = scroller.current
      const line = jump.current < 0 && !placed.current ? start : jump.current
      const row = line < 0 ? -1 : (built.rowOfLine[line] ?? -1)
      if (!el || row < 0 || size.w === 0) return
      jump.current = -1
      placed.current = true
      el.scrollTop = Math.max(0, (offsets[row] ?? 0) - el.clientHeight / 3)
      setTop(el.scrollTop)
    },
    [built, offsets, size.w, start],
  )

  useEffect(
    function followTheEnd() {
      const el = scroller.current
      if (follow && el) el.scrollTop = el.scrollHeight
    },
    [follow, total],
  )

  const goTo = (idx: number) => {
    const line = lines[idx]
    if (!line) return
    jump.current = idx
    setChosen(idx)
    setFollow(false)
    setOpen((o) => ({ ...o, [line.section]: true }))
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
    const el = scroller.current
    if (!el) return
    placed.current = true
    setTop(el.scrollTop)
    if (follow && el.scrollHeight - el.scrollTop - el.clientHeight > 48) setFollow(false)
  }

  const yOf = (idx: number): number => {
    const line = lines[idx]
    if (!line || total === 0) return 0
    const r = built.rowOfLine[idx] ?? -1
    return ((offsets[r >= 0 ? r : (built.rowOfSection[line.section] ?? 0)] ?? 0) / total) * 100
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

  const first = rowAt(offsets, Math.max(0, top - OVERSCAN))
  const last = rowAt(offsets, top + size.h + OVERSCAN) + 1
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
        follow={running ? { on: follow, toggle: () => setFollow((f) => !f) } : undefined}
        wrap={compact ? undefined : { on: wrap, toggle: () => setWrap((w) => !w) }}
        all={
          compact || sections.length < 2
            ? undefined
            : {
                open: allOpen,
                toggle: () => setOpen(Object.fromEntries(sections.map((s) => [s.index, !allOpen]))),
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
                      onToggle={() => setOpen((cur) => ({ ...cur, [section]: !isOpen(section) }))}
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
            {bucketed(hits.map(yOf), 2).map((b) => (
              <span key={`m${b}`} className="log-mark is-hit" style={{ insetBlockStart: `${b / 2}%` }} />
            ))}
            {bucketed(failures.map(yOf), 2).map((b) => (
              <span key={`f${b}`} className="log-mark is-fail" style={{ insetBlockStart: `${b / 2}%` }} />
            ))}
          </div>
        ) : null}
      </div>
    </div>
  )
}
