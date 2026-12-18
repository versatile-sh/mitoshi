import {
  useDeferredValue,
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import { runHref, type LogFocus, type RunFocus } from '../../app/route'
import { useClipboard } from '../../lib/clipboard'
import { duration } from '../../lib/format'
import type { StepView } from '../../model/types'
import { Badge, Button, Icon, StatusIcon } from '../../ui'
import type { Annotation } from '../diagnosis/types'
import {
  anchorNotes,
  bucketed,
  buildRows,
  noteText,
  offsetsOf,
  rowAt,
  searchLines,
  type Metrics,
  type Row,
} from './layout'
import { indexOfLine } from './parse'
import type { LogSection, ParsedLog } from './types'

type Size = { w: number; h: number; fontPx: number; lineH: number; rem: number }

const initialSize: Size = { w: 0, h: 560, fontPx: 12, lineH: 20, rem: 16 }
const OVERSCAN = 400

const cycle = (list: readonly number[], from: number, dir: 1 | -1): number =>
  list.length === 0 ? -1 : (from + dir + list.length) % list.length

const highlight = (text: string, q: string): ReactNode => {
  const needle = q.trim().toLowerCase()
  if (needle.length < 2) return text
  const low = text.toLowerCase()
  const out: ReactNode[] = []
  let at = 0
  let hit = low.indexOf(needle)
  while (hit >= 0) {
    if (hit > at) out.push(text.slice(at, hit))
    out.push(<mark key={hit}>{text.slice(hit, hit + needle.length)}</mark>)
    at = hit + needle.length
    hit = low.indexOf(needle, at)
  }
  out.push(text.slice(at))
  return out
}

const stepFor = (
  section: LogSection,
  sections: readonly LogSection[],
  steps: readonly StepView[],
): StepView | undefined =>
  steps.find((s) => s.name === section.title) ??
  (sections.length === steps.length ? steps[section.index] : undefined)

export type LogLink = Pick<RunFocus, 'tab' | 'pane'>

export type LogViewProps = {
  parsed: ParsedLog
  steps: StepView[]
  annotations: Annotation[]
  failureLines: number[]
  runKey: { repo: string; id: number; attempt: number }
  jobId: number
  focus: LogFocus
  link: LogLink
  running: boolean
}

export const LogView = ({
  parsed,
  steps,
  annotations,
  failureLines,
  runKey,
  jobId,
  focus,
  link,
  running,
}: LogViewProps) => {
  const scroller = useRef<HTMLDivElement>(null)
  const [, setTick] = useState(0)
  const [size, setSize] = useState<Size>(initialSize)
  const [top, setTop] = useState(0)
  const [wrap, setWrap] = useState(true)
  const [follow, setFollow] = useState(running)
  const [query, setQuery] = useState('')
  const [match, setMatch] = useState(-1)
  const [fail, setFail] = useState(-1)
  const [picked, setPicked] = useState<number | null>(null)
  const [copied, copy] = useClipboard()
  const deferred = useDeferredValue(query)
  const { lines, sections } = parsed

  const focusIdx = useMemo(
    () => (focus.line && lines.length ? indexOfLine(lines, focus.line) : -1),
    [focus.line, lines],
  )

  const failing = useMemo(
    () =>
      [
        ...new Set([
          ...lines.flatMap((l, i) => (l.failing ? [i] : [])),
          ...failureLines.map((n) => indexOfLine(lines, n)).filter((i) => i >= 0),
        ]),
      ].toSorted((a, b) => a - b),
    [lines, failureLines],
  )

  const { anchored, loose } = useMemo(() => anchorNotes(lines, annotations), [lines, annotations])

  const defaults = useMemo(() => {
    const flagged = new Set<number>()
    for (const i of failing) flagged.add(lines[i]?.section ?? -1)
    for (const i of anchored.keys()) flagged.add(lines[i]?.section ?? -1)
    if (flagged.size === 0 && lines.length <= 2000) return sections.map(() => true)
    return sections.map((s) => flagged.has(s.index))
  }, [failing, anchored, lines, sections])

  const focusSection = useMemo(
    () =>
      focusIdx >= 0
        ? (lines[focusIdx]?.section ?? -1)
        : focus.step
          ? (sections.find((s) => stepFor(s, sections, steps)?.number === focus.step)?.index ?? -1)
          : -1,
    [focusIdx, focus.step, lines, sections, steps],
  )
  const jump = useRef<number | null>(
    focusIdx >= 0 ? focusIdx : focusSection >= 0 ? (sections[focusSection]?.from ?? null) : null,
  )
  const [open, setOpen] = useState<Record<number, boolean>>(() =>
    focusSection >= 0 ? { [focusSection]: true } : {},
  )
  const errorCounts = useMemo(
    () => sections.map((s) => lines.slice(s.from, s.to).filter((l) => l.level === 'error').length),
    [sections, lines],
  )

  const isOpen = (s: number): boolean => open[s] ?? defaults[s] ?? false

  const built = useMemo(
    () => buildRows(parsed, (s) => open[s] ?? defaults[s] ?? false, anchored),
    [parsed, open, defaults, anchored],
  )

  const digits = String(lines.at(-1)?.n ?? 1).length
  const charW = size.fontPx * 0.6
  const gutterW = digits * charW + size.rem
  const metrics: Metrics = useMemo(
    () => ({
      cpl: size.w === 0 ? 100000 : Math.max(16, Math.floor((size.w - gutterW - size.rem * 1.5) / charW)),
      lineH: size.lineH,
      headH: size.rem * 2,
      wrap,
    }),
    [size, gutterW, charW, wrap],
  )
  const offsets = useMemo(() => offsetsOf(built.rows, lines, metrics), [built.rows, lines, metrics])
  const total = offsets[built.rows.length] ?? 0

  const hits = useMemo(() => searchLines(lines, deferred), [lines, deferred])
  const hitSet = useMemo(() => new Set(hits), [hits])

  const scrollToRow = (row: number) => {
    const el = scroller.current
    if (!el || row < 0) return
    el.scrollTop = Math.max(0, (offsets[row] ?? 0) - el.clientHeight / 3)
  }

  useEffect(() => {
    const el = scroller.current
    if (!el) return undefined
    const measure = () => {
      const cs = getComputedStyle(el)
      setSize({
        w: el.clientWidth,
        h: el.clientHeight,
        fontPx: parseFloat(cs.fontSize) || 12,
        lineH: parseFloat(cs.lineHeight) || 20,
        rem: parseFloat(getComputedStyle(document.documentElement).fontSize) || 16,
      })
    }
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  useEffect(() => {
    const idx = jump.current
    if (idx === null || size.w === 0) return
    const row = built.rowOfLine[idx] ?? -1
    if (row < 0) return
    jump.current = null
    scrollToRow(row)
  })

  useEffect(() => {
    const el = scroller.current
    if (follow && el) el.scrollTop = el.scrollHeight
  }, [follow, total])

  const goTo = (idx: number) => {
    const line = lines[idx]
    if (!line) return
    jump.current = idx
    setOpen((o) => ({ ...o, [line.section]: true }))
    setTick((t) => t + 1)
    setFollow(false)
  }

  const nextMatch = (dir: 1 | -1) => {
    const n = cycle(hits, match, dir)
    setMatch(n)
    if (n >= 0) goTo(hits[n] ?? 0)
  }
  const nextFail = (dir: 1 | -1) => {
    const n = cycle(failing, fail, dir)
    setFail(n)
    if (n >= 0) goTo(failing[n] ?? 0)
  }

  const allOpen = sections.every((s) => isOpen(s.index))
  const toggleAll = () => setOpen(Object.fromEntries(sections.map((s) => [s.index, !allOpen])))

  const linkTo = (idx: number): string => {
    const line = lines[idx]
    if (!line) return ''
    const section = sections[line.section]
    const stepNo = section ? stepFor(section, sections, steps)?.number : undefined
    const hash = runHref(runKey, { ...link, job: jobId, ...(stepNo ? { step: stepNo } : {}), line: line.n })
    return `${location.origin}${location.pathname}${hash}`
  }

  const onScroll = () => {
    const el = scroller.current
    if (!el) return
    setTop(el.scrollTop)
    if (follow && el.scrollHeight - el.scrollTop - el.clientHeight > 48) setFollow(false)
  }

  const onSearchKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') {
      e.preventDefault()
      nextMatch(e.shiftKey ? -1 : 1)
    } else if (e.key === 'Escape') {
      setQuery('')
      setMatch(-1)
    }
  }

  const first = rowAt(offsets, Math.max(0, top - OVERSCAN))
  const visible: { row: Row; i: number }[] = []
  for (let i = first; i < built.rows.length && (offsets[i] ?? 0) < top + size.h + OVERSCAN; i++) {
    const row = built.rows[i]
    if (row) visible.push({ row, i })
  }

  const yOf = useMemo(
    () =>
      (idx: number): number => {
        const line = lines[idx]
        if (!line || total === 0) return 0
        const r = built.rowOfLine[idx] ?? -1
        const row = r >= 0 ? r : (built.rowOfSection[line.section] ?? 0)
        return ((offsets[row] ?? 0) / total) * 100
      },
    [lines, built, offsets, total],
  )
  const failMarks = useMemo(() => bucketed(failing.map(yOf), 2), [failing, yOf])
  const hitMarks = useMemo(() => bucketed(hits.map(yOf), 2), [hits, yOf])

  const status =
    query.trim().length < 2 ? '' : hits.length === 0 ? 'No matches' : `${match + 1 || '–'} / ${hits.length}`

  const renderRow = ({ row, i }: { row: Row; i: number }) => {
    const y = offsets[i] ?? 0
    const h = (offsets[i + 1] ?? 0) - y
    const style = { transform: `translateY(${y}px)`, blockSize: `${h}px` }
    if (row.kind === 'head') {
      const s = sections[row.section]
      if (!s) return null
      const st = stepFor(s, sections, steps)
      const errors = errorCounts[s.index] ?? 0
      const o = isOpen(s.index)
      return (
        <div key={`h${s.index}`} className="log-row log-head" style={style}>
          <button
            type="button"
            className="log-head-btn"
            aria-expanded={o}
            onClick={() => setOpen((cur) => ({ ...cur, [s.index]: !o }))}
          >
            <Icon name="arrow-down" size={14} className={o ? 'log-chev' : 'log-chev is-closed'} />
            {st ? <StatusIcon status={st.status} conclusion={st.conclusion} size={14} /> : null}
            <span className="log-head-title">{st?.name ?? (s.title || 'Job setup')}</span>
            {errors ? <Badge tone="danger">{`${errors} ${errors === 1 ? 'error' : 'errors'}`}</Badge> : null}
            <span className="log-head-meta mono muted">{s.to - s.from} lines</span>
            {st && st.status !== 'pending' ? (
              <span className="log-head-dur mono">{duration(st.duration_s)}</span>
            ) : null}
          </button>
        </div>
      )
    }
    if (row.kind === 'note') {
      return (
        <div key={`n${row.idx}-${i}`} className={`log-row log-note is-${row.note.level}`} style={style}>
          <span className="log-num" aria-hidden />
          <span className="log-text">
            <Icon name="alert" size={12} /> {noteText(row.note)}
          </span>
        </div>
      )
    }
    const l = lines[row.idx]
    if (!l) return null
    const cls = [
      'log-row',
      `lvl-${l.level}`,
      l.failing ? 'is-failing' : '',
      row.idx === focusIdx || row.idx === picked ? 'is-focus' : '',
      hitSet.has(row.idx) ? 'is-hit' : '',
      hits[match] === row.idx ? 'is-hit-cur' : '',
    ]
      .filter(Boolean)
      .join(' ')
    return (
      <div key={`l${row.idx}`} className={cls} style={style}>
        <button
          type="button"
          className="log-num mono"
          title={`Copy link to line ${l.n}`}
          aria-label={`Copy link to line ${l.n}`}
          onClick={() => {
            setPicked(row.idx)
            void copy(linkTo(row.idx))
          }}
        >
          {l.n}
        </button>
        <span className="log-text">{hitSet.has(row.idx) ? highlight(l.text, deferred) : l.text || ' '}</span>
      </div>
    )
  }

  return (
    <div className="logs">
      <div className="log-toolbar" role="toolbar" aria-label="Log tools">
        <label className="log-search">
          <Icon name="search" size={14} />
          <input
            type="search"
            value={query}
            placeholder="Search this log"
            aria-label="Search this log"
            onChange={(e) => {
              setQuery(e.target.value)
              setMatch(-1)
            }}
            onKeyDown={onSearchKey}
          />
          <span className="log-search-count mono" role="status" aria-live="polite">
            {status}
          </span>
        </label>
        <Button
          variant="ghost"
          icon="arrow-up"
          aria-label="Previous match"
          disabled={hits.length === 0}
          onClick={() => nextMatch(-1)}
        />
        <Button
          variant="ghost"
          icon="arrow-down"
          aria-label="Next match"
          disabled={hits.length === 0}
          onClick={() => nextMatch(1)}
        />
        <span className="log-sep" aria-hidden />
        <Button variant="ghost" icon="flag" disabled={failing.length === 0} onClick={() => nextFail(1)}>
          {failing.length ? `Next failure (${failing.length})` : 'No failures'}
        </Button>
        <span className="log-toolbar-end">
          <span className="log-copied" role="status" aria-live="polite">
            {copied ? 'Link copied' : ''}
          </span>
          {running ? (
            <Button
              variant="ghost"
              className={follow ? 'is-on' : ''}
              aria-pressed={follow}
              icon="arrow-down"
              onClick={() => setFollow((f) => !f)}
            >
              Follow
            </Button>
          ) : null}
          <Button
            variant="ghost"
            className={wrap ? 'is-on' : ''}
            aria-pressed={wrap}
            onClick={() => setWrap((w) => !w)}
          >
            Wrap lines
          </Button>
          <Button variant="ghost" onClick={toggleAll}>
            {allOpen ? 'Collapse all' : 'Expand all'}
          </Button>
        </span>
      </div>
      {loose.length ? (
        <ul className="log-loose" aria-label="Annotations">
          {loose.map((a, i) => (
            <li key={`${a.job_id}-${i}`} className={`is-${a.level}`}>
              <Icon name="alert" size={12} />
              <span className="mono">
                {a.path ? `${a.path}${a.start_line ? `:${a.start_line}` : ''}` : a.level}
              </span>
              <span>
                {a.title ? `${a.title}. ` : ''}
                {a.message}
              </span>
            </li>
          ))}
        </ul>
      ) : null}
      <div className="log-frame">
        <div
          ref={scroller}
          className={wrap ? 'log-scroll' : 'log-scroll is-nowrap'}
          style={{ ['--log-gutter' as string]: `${gutterW}px` }}
          tabIndex={0}
          role="region"
          aria-label={`Log output, ${lines.length} lines`}
          onScroll={onScroll}
        >
          <div className="log-spacer" style={{ blockSize: `${total}px` }}>
            {visible.map(renderRow)}
          </div>
        </div>
        <div className="log-marks" aria-hidden>
          {hitMarks.map((b) => (
            <span key={`m${b}`} className="log-mark is-hit" style={{ insetBlockStart: `${b / 2}%` }} />
          ))}
          {failMarks.map((b) => (
            <button
              key={`f${b}`}
              type="button"
              tabIndex={-1}
              className="log-mark is-fail"
              style={{ insetBlockStart: `${b / 2}%` }}
              onClick={() => {
                const target = failing.find((i) => Math.round(yOf(i) * 2) === b)
                if (target !== undefined) goTo(target)
              }}
            />
          ))}
        </div>
      </div>
    </div>
  )
}
