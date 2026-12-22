import { describe, expect, it } from 'vite-plus/test'
import { lanePaths } from './tracks'

const bands = [
  { y: 4, h: 4 },
  { y: 1, h: 10 },
]

describe('the marks of a lane', () => {
  it('stand where their time is, each tone in its band', () => {
    expect(
      lanePaths(
        [
          { from: 0, to: 50, tone: 0 },
          { from: 90, to: 90, tone: 1 },
        ],
        bands,
        100,
        100,
      ),
    ).toEqual(['M0 4H49V8H0Z', 'M90 1H92V11H90Z'])
  })

  it('are never too thin to see, also at the end', () => {
    expect(lanePaths([{ from: 100, to: 100, tone: 1 }], bands, 100, 50)[1]).toBe('M48 1H50V11H48Z')
  })

  it('become one path however many there are', () => {
    const marks = Array.from({ length: 50_000 }, (_, i) => ({ from: i, to: i + 1, tone: 0 }))
    expect(lanePaths(marks, bands, 50_000, 800)[0]).toBe('M0 4H800V8H0Z')
  })

  it('stay on the lane when a time is outside it, and draw nothing without room', () => {
    expect(lanePaths([{ from: -500, to: 9e9, tone: 0 }], bands, 100, 40)[0]).toBe('M0 4H39V8H0Z')
    expect(lanePaths([{ from: 0, to: 1, tone: 7 }], bands, 100, 40)).toEqual(['', ''])
    expect(lanePaths([{ from: 0, to: 1, tone: 0 }], bands, 100, 0)).toEqual(['', ''])
  })
})
