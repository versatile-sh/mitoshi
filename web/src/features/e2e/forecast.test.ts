import { describe, expect, it } from 'vite-plus/test'
import sample from '../../../public/demo/run/e2e/timeline-machines.json'
import partial from '../../../public/demo/run/e2e/timeline.json'
import { forecastText, howText, noForecastText, someChoices, type Forecast } from './forecast'
import { readTimeline } from './read'

const forecastOf = (body: unknown): Forecast => {
  const f = readTimeline(body).machines[0]?.forecast
  if (!f) throw new Error('no forecast')
  return f
}

const forecast = (over: Partial<Forecast>): Forecast => ({
  machines: 4,
  idle: 0,
  workers: 1,
  others: 0,
  duration_ms: 600_000,
  machine_ms: 2_000_000,
  overhead_ms: 60_000,
  model_ms: 600_000,
  best: 4,
  limit: null,
  choices: [
    { machines: 2, duration_ms: 1_000_000, machine_ms: 1_880_000 },
    { machines: 3, duration_ms: 700_000, machine_ms: 1_940_000 },
    { machines: 4, duration_ms: 590_000, machine_ms: 2_000_000 },
    { machines: 5, duration_ms: 560_000, machine_ms: 2_060_000 },
    { machines: 6, duration_ms: 560_000, machine_ms: 2_120_000 },
  ],
  ...over,
})

const upTo = (n: number) =>
  Array.from({ length: n }, (_, i) => ({ machines: i + 1, duration_ms: 1000, machine_ms: 1000 }))

const listed = (f: Partial<Forecast>): number[] => someChoices(forecast(f)).map((c) => c.machines)

describe('what another number of machines would change', () => {
  it('names the best number with its duration, the difference and the price', () => {
    expect(forecastText(forecastOf(sample))).toBe(
      '7 machines instead of 4, files divided by time: 3m 40s, 3m 09s less, 3 more machine minutes. More than 7 do not help: checkout.spec.ts alone takes 2m 28s.',
    )
  })

  it('names fewer machines when they take about as long', () => {
    expect(forecastText(forecast({ best: 3, duration_ms: 690_000 }))).toBe(
      '3 machines instead of 4, files divided by time: 11m 40s, 10s more, 1 fewer machine minute.',
    )
    expect(forecastText(forecast({ best: 3, duration_ms: 700_400, machine_ms: 1_950_000 }))).toBe(
      '3 machines instead of 4, files divided by time: 11m 40s, the same time, about the same machine time.',
    )
  })

  it('says that the present number is enough, and what the fastest one would still save', () => {
    expect(forecastText(forecast({}))).toBe('4 machines are enough: 5 would save 40s.')
    expect(forecastText(forecast({ duration_ms: 560_500 }))).toBe(
      '4 machines are enough: no other number is faster.',
    )
    const short = forecast({
      machines: 1,
      best: 1,
      duration_ms: 95_000,
      machine_ms: 95_000,
      model_ms: 95_000,
      limit: {
        machines: 2,
        duration_ms: 18_320,
        job: '',
        spec: 'cypress/e2e/profile.cy.ts',
        title: '',
        tests: 0,
      },
      choices: [
        { machines: 1, duration_ms: 95_000, machine_ms: 95_000 },
        { machines: 2, duration_ms: 92_470, machine_ms: 168_250 },
      ],
    })
    expect(forecastText(short)).toBe(
      '1 machine is enough: 2 would save 2.5s. More than 2 do not help: profile.cy.ts alone takes 18s.',
    )
  })

  it('says first how many machines had nothing to run', () => {
    expect(forecastText(forecast({ idle: 1 }))).toBe(
      '1 of the 4 machines had nothing to run. 4 machines are enough: 5 would save 40s.',
    )
    expect(forecastText(forecast({ idle: 2, best: 3, duration_ms: 690_000 }))).toBe(
      '2 of the 4 machines had nothing to run. 3 machines instead of 4, files divided by time: 11m 40s, 10s more, 1 fewer machine minute.',
    )
  })

  it('says what the same machines gain when only the division of the files changes', () => {
    expect(forecastText(forecast({ duration_ms: 800_000 }))).toBe(
      '4 machines are enough, files divided by time: 9m 50s, 3m 30s less.',
    )
  })

  it('names what keeps more machines from helping', () => {
    const limit = { machines: 4, duration_ms: 540_000, job: '', spec: 'e2e/pay.spec.ts', title: '', tests: 9 }
    const text = (over: Partial<NonNullable<Forecast['limit']>>): string =>
      forecastText(forecast({ limit: { ...limit, ...over } })).split('. ')[1] ?? ''
    expect(text({})).toBe('More machines do not help: pay.spec.ts alone takes 9m 00s.')
    expect(text({ title: 'pays with a card' })).toBe(
      'More machines do not help: 9 tests of pay.spec.ts wait for each other and take 9m 00s.',
    )
    expect(text({ title: 'pays with a card', tests: 1 })).toBe(
      'More machines do not help: one test of pay.spec.ts takes 9m 00s.',
    )
    expect(text({ machines: 5, job: 'installer', spec: '' })).toBe(
      'More than 5 do not help: the job installer ends 9m 00s after the start.',
    )
  })
})

describe('how the numbers come about', () => {
  it('names the whole path of the file, the workers and the machines that stay the same', () => {
    expect(howText(forecastOf(sample))[0]).toBe(
      'More than 7 do not help: tests/checkout.spec.ts alone takes 2m 28s.',
    )
    expect(howText(forecast({ workers: 4, others: 1 }))).toEqual([
      'The files are divided by their times: the longest first, each to the machine with the least work, with 4 workers on a machine.',
      'A machine also costs 1m 00s outside its tests, the mean of this run. 1 machine runs tests beside them and stays the same.',
      'For the files as this run divided them, the same arithmetic gives 10m 00s, the time it took.',
    ])
  })

  it('says how far the arithmetic is from the time the run took', () => {
    expect(howText(forecast({ model_ms: 583_800, others: 2 })).slice(1)).toEqual([
      'A machine also costs 1m 00s outside its tests, the mean of this run. 2 machines run tests beside them and stay the same.',
      'For the files as this run divided them, the same arithmetic gives 9m 44s, 2.7% less than it took.',
    ])
  })
})

describe('the numbers in the list', () => {
  it('are all of them for a small run', () => {
    expect(listed({ choices: upTo(16) })).toHaveLength(16)
  })

  it('are round numbers for a large one, with the present, the best and the one where the limit begins', () => {
    const limit = { machines: 27, duration_ms: 1000, job: 'installer', spec: '', title: '', tests: 0 }
    expect(listed({ machines: 40, best: 26, limit, choices: upTo(80) })).toEqual([
      1, 10, 20, 26, 27, 30, 40, 50, 60, 70, 80,
    ])
    expect(listed({ machines: 9, best: 5, choices: upTo(18) })).toEqual([
      1, 2, 4, 5, 6, 8, 9, 10, 12, 14, 16, 18,
    ])
    expect(listed({ machines: 500, best: 500, choices: upTo(1000) })).toEqual([
      1, 100, 200, 300, 400, 500, 600, 700, 800, 900, 1000,
    ])
  })

  it('stay a table that can be read when the reader asks for more of them', () => {
    expect(someChoices(forecast({ machines: 80, choices: upTo(160) }), 100)).toHaveLength(160)
    expect(someChoices(forecast({ machines: 500, best: 500, choices: upTo(1000) }), 100)).toHaveLength(101)
  })
})

describe('a run without a forecast', () => {
  it('has its reason and no number', () => {
    const [answer] = readTimeline(partial).machines
    expect(answer).toEqual({ framework: 'playwright', reason: 'partial', forecast: null })
    expect(noForecastText('partial')).toBe(
      'What another number of machines would change is not available: a shard left no report or stopped early.',
    )
    expect(noForecastText('rerun')).toBe(
      'What another number of machines would change is not available: this attempt kept results of an earlier one.',
    )
  })

  it('survives an answer it does not know', () => {
    expect(noForecastText('constructor')).toBe(
      'What another number of machines would change is not available: its times are not known.',
    )
    expect(readTimeline({ machines: [{ forecast: { machines: 4, choices: [] } }, {}] }).machines).toEqual([
      { framework: '', reason: '', forecast: null },
      { framework: '', reason: '', forecast: null },
    ])
    expect(readTimeline({ lanes: [] }).machines).toEqual([])
  })
})
