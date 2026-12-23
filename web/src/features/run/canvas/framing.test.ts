import { beforeEach, describe, expect, it } from 'vite-plus/test'
import { createFraming, type Framing, type Step } from './framing'
import type { Layout, Placed } from './layout'
import type { Spot } from './moves'
import type { View } from './viewport'

const ROOM = { width: 1000, height: 600 }

const box = (id: string, x: number, y: number, over: Partial<Placed> = {}): Placed => ({
  id,
  x,
  y,
  width: 200,
  height: 50,
  ...over,
})

const picture = (...all: Placed[]): Layout => ({
  boxes: new Map(all.map((b) => [b.id, b])),
  wires: [],
  width: Math.max(...all.map((b) => b.x + b.width)),
  height: Math.max(...all.map((b) => b.y + b.height)),
})

const spot = (job: number, { id, x, y, width, height }: Placed): Spot => ({
  job,
  box: id,
  x,
  y,
  width,
  height,
})

const plan = box('plan', 0, 300)

const build = box('build', 1500, 0)

const test = box('test', 1500, 600)

const before = picture(plan, build, test)

const lower = (by: number): Layout =>
  picture(box('plan', 0, 300 + by), box('build', 1500, by), box('test', 1500, 600 + by), box('late', 1800, 0))

const onScreen = (v: View, layout: Layout, id: string): { x: number; y: number } => {
  const at = layout.boxes.get(id) ?? box(id, NaN, NaN)
  return { x: Math.round(v.x + at.x * v.z), y: Math.round(v.y + at.y * v.z) }
}

let framing: Framing

const isInSight = (id: string): boolean => {
  const at = onScreen(framing.view(), before, id)
  const { z } = framing.view()
  return at.x >= 0 && at.y >= 0 && at.x + 200 * z <= ROOM.width && at.y + 50 * z <= ROOM.height
}

const whole = (layout: Layout): Step => {
  const other = createFraming()
  other.enter(ROOM)
  return other.lay(layout) ?? { to: { x: NaN, y: NaN, z: NaN }, way: 'now' }
}

const stands = (of: Framing, layout: Layout, id: string) => ({
  ...onScreen(of.view(), layout, id),
  z: of.view().z,
})

const back = (room = ROOM): Framing => {
  const again = createFraming()
  again.enter(room, framing.left())
  return again
}

beforeEach(() => {
  framing = createFraming()
  framing.enter(ROOM)
})

describe('where the picture stands at the start', () => {
  it('is in the middle with all of it in sight, at once', () => {
    const step = framing.lay(before)
    expect(step?.way).toBe('now')
    expect(onScreen(framing.view(), before, 'plan').x).toBeGreaterThan(0)
    expect(onScreen(framing.view(), before, 'test').x + 200 * framing.view().z).toBeLessThan(ROOM.width)
    expect(framing.next()).toBeNull()
  })

  it('waits for the size of the stage', () => {
    framing.enter({ width: 0, height: 0 })
    expect(framing.lay(before)).toBeNull()
    expect(framing.resize(ROOM)).toEqual(whole(before))
  })

  it('says the scale it opens at, whole or in part', () => {
    const readings = [0.2, 0.8].flatMap((least) =>
      ['test', undefined].map((first) => ({ least, first, kind: '' })),
    )
    for (const reading of readings) {
      const other = createFraming()
      other.enter(ROOM)
      other.lay(before, reading)
      expect(other.start()).toBe(other.view().z)
    }
  })

  it('has the job of the address in sight', () => {
    framing.enter({ width: 0, height: 0 })
    framing.lay(before)
    framing.pick(7, spot(7, box('test', 1500, 5000)))
    expect(framing.resize(ROOM)?.to.y).toBeLessThan(-1000)
  })
})

describe('a run too large to be read whole', () => {
  const reading = { least: 0.8, first: 'test', kind: '' }

  beforeEach(() => {
    framing.lay(before, reading)
  })

  it('opens at a scale that can be read, with the box to begin at in sight', () => {
    expect(framing.view().z).toBe(0.8)
    expect(isInSight('test')).toBe(true)
    expect(isInSight('plan')).toBe(false)
  })

  it('goes to all of it and back to that start', () => {
    const start = framing.view()
    expect(framing.next()).toBe('all')
    expect(framing.fit()).toEqual({ ...whole(before), way: 'glide' })
    expect(framing.next()).toBe('start')
    expect(framing.start()).toBe(0.8)
    expect(framing.fit()).toEqual({ to: start, way: 'glide' })
  })

  it('shows all of it from wherever the reader went', () => {
    framing.pan(-50, 0)
    expect(framing.next()).toBe('all')
    expect(framing.fit()).toEqual({ ...whole(before), way: 'glide' })
  })

  it('keeps all of it in sight when the room changes after the reader asked for it', () => {
    framing.fit()
    framing.resize({ width: 500, height: 600 })
    expect(framing.view().z).toBeLessThan(0.3)
    expect(framing.next()).toBe('start')
  })

  it('leaves what is in the middle where it is when the run goes on', () => {
    const seen = onScreen(framing.view(), before, 'test')
    expect(framing.lay(lower(200), reading)?.way).toBe('cut')
    expect(onScreen(framing.view(), lower(200), 'test')).toEqual(seen)
    expect(framing.view().z).toBe(0.8)
  })

  it('begins again when the letters turn out to be wider', () => {
    expect(framing.lay(before, { ...reading, least: 0.9 })).toMatchObject({ to: { z: 0.9 }, way: 'now' })
    framing.pan(-50, 0)
    expect(framing.lay(before, reading)).toBeNull()
  })
})

describe('a picture that was drawn before it was known which job waits for which', () => {
  const alone = picture(box('lint', 0, 0), box('plan', 0, 100), box('test', 0, 200))
  const early = { least: 0.9, first: 'lint', kind: 'jobs' }
  const whenKnown = { least: 0.8, first: 'test', kind: 'graph' }
  const start = (): View => {
    const other = createFraming()
    other.enter(ROOM)
    other.lay(before, whenKnown)
    return other.view()
  }

  it('gives way to the start of the picture that knows it', () => {
    framing.lay(alone, early)
    expect(framing.lay(before, whenKnown)).toEqual({ to: start(), way: 'cut' })
  })

  it('has the job of the address in sight in both', () => {
    framing.lay(alone, early)
    framing.pick(7, spot(7, box('plan', 0, 100)))
    framing.lay(before, whenKnown)
    expect(isInSight('plan')).toBe(false)
    framing.pick(7, spot(7, plan))
    expect(isInSight('plan')).toBe(true)
  })

  it('leaves the reader at the scale they chose', () => {
    framing.lay(alone, early)
    framing.zoom(1.5)
    const { z } = framing.view()
    framing.lay(before, whenKnown)
    expect(framing.view().z).toBe(z)
  })

  it('does not lose how the picture was left', () => {
    framing.lay(before, whenKnown)
    framing.zoom(2, { x: 500, y: 300 })
    const again = back()
    again.lay(picture(box('lint', 0, 0)), early)
    again.lay(before, whenKnown)
    expect(stands(again, before, 'build')).toEqual(stands(framing, before, 'build'))
  })
})

describe('a run that just fits at a scale that can be read', () => {
  const { z } = whole(before).to

  beforeEach(() => {
    framing.lay(before, { least: z * 1.02, first: 'test', kind: '' })
  })

  it('is whole at that scale, with nothing more to show', () => {
    expect(framing.view().z).toBe(z * 1.02)
    expect(['plan', 'build', 'test'].filter((id) => !isInSight(id))).toEqual([])
    expect(framing.next()).toBeNull()
  })

  it('goes back to that scale when the reader asks for everything', () => {
    const start = framing.view()
    framing.pan(400, 0)
    expect(framing.next()).toBe('all')
    expect(framing.fit()).toEqual({ to: start, way: 'glide' })
    expect(framing.next()).toBeNull()
  })
})

describe('a report of a run that goes on', () => {
  beforeEach(() => {
    framing.lay(before)
  })

  it('moves nothing when everything stands where it stood', () => {
    expect(framing.lay(picture(plan, build, test))).toBeNull()
  })

  it('shows the whole picture again when it grew and nobody moved it', () => {
    expect(framing.lay(lower(200))).toEqual({ ...whole(lower(200)), way: 'glide' })
  })

  it('leaves what the reader looks at where it is', () => {
    framing.zoom(4, { x: 0, y: 0 })
    framing.pan(-600, -200)
    const seen = onScreen(framing.view(), before, 'plan')
    const step = framing.lay(lower(200))
    expect(step?.way).toBe('cut')
    expect(onScreen(framing.view(), lower(200), 'plan')).toEqual(seen)
  })

  it('leaves the picked job where it is', () => {
    framing.pick(7, spot(7, test))
    const seen = onScreen(framing.view(), before, 'test')
    framing.lay(lower(200))
    expect(onScreen(framing.view(), lower(200), 'test')).toEqual(seen)
    expect(framing.next()).toBeNull()
  })

  it('leaves what the reader looks at where it is once the picked job is out of sight', () => {
    framing.pick(7, spot(7, test))
    framing.zoom(4, { x: 0, y: 0 })
    framing.pan(-600, -200)
    const seen = onScreen(framing.view(), before, 'plan')
    framing.lay(lower(200))
    expect(onScreen(framing.view(), lower(200), 'plan')).toEqual(seen)
  })

  it('does not go back to the picked job after the reader left it', () => {
    framing.pick(7, spot(7, test))
    framing.pan(-700, -400)
    const left = framing.view()
    expect(framing.lay(picture(plan, build, test))).toBeNull()
    expect(framing.pick(7, spot(7, test))).toBeNull()
    expect(framing.view()).toEqual(left)
  })
})

describe('a matrix that is opened', () => {
  it('keeps its head under the pointer, and what stands around it makes room at once', () => {
    framing.lay(before)
    framing.keep('build')
    const seen = onScreen(framing.view(), before, 'build')
    const after = picture(
      box('plan', 0, 700),
      box('build', 1500, 90, { height: 900 }),
      box('test', 1500, 1100),
    )
    expect(framing.lay(after)?.way).toBe('cut')
    expect(onScreen(framing.view(), after, 'build')).toEqual(seen)
    expect(framing.next()).toBe('all')
  })
})

describe('a picked job', () => {
  const narrow = { width: 500, height: 600 }

  beforeEach(() => {
    framing.lay(before)
  })

  it('comes in sight when the panel takes half of the stage', () => {
    framing.pick(7, spot(7, test))
    const step = framing.resize(narrow)
    expect(step?.way).toBe('glide')
    expect(onScreen(framing.view(), before, 'test').x + 200 * framing.view().z).toBeLessThan(narrow.width)
  })

  it('leaves the picture alone when the reader moved it since', () => {
    framing.pick(7, spot(7, test))
    framing.pan(5, 5)
    expect(framing.resize(narrow)).toBeNull()
  })

  it('gives all of the picture back when its panel is closed', () => {
    framing.pick(7, spot(7, test))
    framing.resize(narrow)
    framing.pick(null, undefined)
    expect(framing.resize(ROOM)).toEqual({ ...whole(before), way: 'glide' })
  })
})

describe('zoom', () => {
  beforeEach(() => {
    framing.lay(before)
  })

  it('leaves the point under the pointer where it is', () => {
    const at = { x: 300, y: 200 }
    const { x, y, z } = framing.view()
    const under = { x: (at.x - x) / z, y: (at.y - y) / z }
    const { to } = framing.zoom(1.5, at)
    expect(to.x + under.x * to.z).toBeCloseTo(at.x)
    expect(to.y + under.y * to.z).toBeCloseTo(at.y)
  })

  it('goes on from where a hand stopped it', () => {
    framing.zoom(2)
    framing.halt({ x: 10, y: 20, z: 0.6 })
    expect(framing.pan(5, 5).to).toEqual({ x: 15, y: 25, z: 0.6 })
  })

  it('shows everything again when asked', () => {
    framing.zoom(2)
    framing.pan(100, 100)
    expect(framing.fit()).toEqual({ ...whole(before), way: 'glide' })
    expect(framing.next()).toBeNull()
  })
})

describe('a canvas the reader comes back to', () => {
  beforeEach(() => {
    framing.lay(before)
  })

  it('stands as it was left', () => {
    framing.zoom(2, { x: 300, y: 200 })
    framing.pan(-40, 30)
    const again = back()
    expect(again.lay(before)?.way).toBe('now')
    expect(stands(again, before, 'plan')).toEqual(stands(framing, before, 'plan'))
    expect(again.next()).toBe('all')
  })

  it('is shown from the start when nobody had moved it', () => {
    expect(framing.left()).toBeUndefined()
    expect(back().lay(before)).toEqual(whole(before))
  })

  it('shows all of it again when all of it was asked for', () => {
    const reading = { least: 0.8, first: 'test', kind: '' }
    framing.lay(before, reading)
    framing.fit()
    const again = back()
    again.lay(before, reading)
    expect(again.view()).toEqual(whole(before).to)
    expect(again.next()).toBe('start')
  })

  it('leaves the picked job where it was, in sight or not', () => {
    framing.pick(7, spot(7, test))
    framing.pan(5000, 0)
    const again = back()
    again.lay(before)
    expect(again.pick(7, spot(7, test))).toBeNull()
    expect(again.pick(8, spot(8, build))).not.toBeNull()
  })

  it('has the same part in the middle of a stage of another size', () => {
    framing.zoom(2, { x: 500, y: 300 })
    const again = back({ width: 800, height: 500 })
    again.lay(before)
    const { x, y, z } = stands(framing, before, 'build')
    expect(stands(again, before, 'build')).toEqual({ x: x - 100, y: y - 50, z })
  })

  it('has the same job where it was after the run went on', () => {
    framing.zoom(4, { x: 0, y: 0 })
    framing.pan(-600, -200)
    const again = back()
    again.lay(lower(200))
    expect(stands(again, lower(200), 'plan')).toEqual(stands(framing, before, 'plan'))
  })

  it('is shown from the start when that job is gone', () => {
    framing.zoom(4, { x: 0, y: 0 })
    framing.pan(-600, -200)
    const other = picture(build, test)
    const again = back()
    expect(again.lay(other)).toEqual(whole(other))
    expect(again.next()).toBeNull()
  })

  it('waits for the size of the stage, and is not forgotten by a reader who does not', () => {
    framing.zoom(2)
    const left = framing.left()
    const again = back({ width: 0, height: 0 })
    expect(again.lay(before)).toBeNull()
    expect(again.left()).toEqual(left)
    again.resize(ROOM)
    expect(stands(again, before, 'plan')).toEqual(stands(framing, before, 'plan'))
  })
})
