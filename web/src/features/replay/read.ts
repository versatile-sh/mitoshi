import { asRecord, list, num, str, texts, type Json } from '../../model/read'
import {
  lineLevels,
  replayParts,
  requestKinds,
  stepKinds,
  type Frame,
  type Line,
  type Place,
  type Point,
  type Replay,
  type ReplayPart,
  type Request,
  type Snapshot,
  type SourceFile,
  type Step,
  type TimingPart,
} from './types'

const known = <T extends string>(all: readonly T[], v: unknown, otherwise: T): T =>
  all.find((x) => x === v) ?? otherwise

const parts = (v: unknown): ReplayPart[] => replayParts.filter((p) => texts(v).includes(p))

const point = (v: unknown): Point | null => {
  const o = asRecord(v)
  return typeof o['x'] === 'number' && typeof o['y'] === 'number' ? { x: num(o['x']), y: num(o['y']) } : null
}

const place = (o: Json): Place => ({ file: num(o['file']), line: num(o['line']), column: num(o['column']) })

const step = (o: Json): Step => ({
  parent: num(o['parent']),
  kind: known(stepKinds, o['kind'], 'action'),
  name: str(o['name']),
  target: str(o['target']),
  start_ms: num(o['start_ms']),
  end_ms: num(o['end_ms']),
  open: o['open'] === true,
  error: str(o['error']),
  before: num(o['before']),
  after: num(o['after']),
  near: o['near'] === true,
  point: point(o['point']),
  source: list(o['source']).map(place),
  log: texts(o['log']),
})

const snapshot = (o: Json): Snapshot => ({
  at_ms: num(o['at_ms']),
  url: str(o['url']),
  width: num(o['width']),
  height: num(o['height']),
})

const frame = (o: Json): Frame => ({
  at_ms: num(o['at_ms']),
  width: num(o['width']),
  height: num(o['height']),
})

const line = (o: Json): Line => ({
  at_ms: num(o['at_ms']),
  level: known(lineLevels, o['level'], 'log'),
  text: str(o['text']),
  where: str(o['where']),
  uncaught: o['uncaught'] === true,
  test: o['test'] === true,
})

const timing = (v: unknown): Request['timing'] => {
  const o = asRecord(v)
  const part = (name: TimingPart): number => num(o[name], -1)
  return {
    dns: part('dns'),
    connect: part('connect'),
    tls: part('tls'),
    send: part('send'),
    wait: part('wait'),
    receive: part('receive'),
  }
}

const request = (o: Json): Request => ({
  at_ms: num(o['at_ms']),
  duration_ms: num(o['duration_ms']),
  method: str(o['method']),
  url: str(o['url']),
  kind: known(requestKinds, o['kind'], 'other'),
  status: num(o['status']),
  status_text: str(o['status_text']),
  failure: str(o['failure']),
  sent_bytes: num(o['sent_bytes'], -1),
  size_bytes: num(o['size_bytes'], -1),
  timing: timing(o['timing']),
})

const file = (o: Json): SourceFile => ({ path: str(o['path']), held: o['held'] === true })

/** Reads the recording of one attempt. */
export const readReplay = (body: unknown): Replay => {
  const o = asRecord(body)
  return {
    media: str(o['media']),
    tool: str(o['tool']),
    version: str(o['version']),
    browser: str(o['browser']),
    duration_ms: num(o['duration_ms']),
    failed: num(o['failed']),
    steps: list(o['steps']).map(step),
    pages: list(o['pages']).map(snapshot),
    frames: list(o['frames']).map(frame),
    console: list(o['console']).map(line),
    requests: list(o['requests']).map(request),
    files: list(o['files']).map(file),
    errors: texts(o['errors']),
    missing: parts(o['missing']),
    cut: parts(o['cut']),
  }
}

/** Reads the text of a source file. */
export const readSource = (body: unknown): string => str(asRecord(body)['text'])
