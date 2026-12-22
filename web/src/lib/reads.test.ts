import { describe, expect, it } from 'vite-plus/test'
import { askersOf, howOf, MOST_ADDRESSES, noteAsked, readAs } from './reads'

const signal = () => new AbortController().signal

describe('how a query reads', () => {
  it('is what the server holds unless something around it says otherwise', () => {
    expect(howOf(signal())).toBe(null)
    expect(readAs('fresh', () => howOf(signal()))).toBe('fresh')
    expect(howOf(signal())).toBe(null)
  })

  it('stays the same for every request of one query, also for those that start later', () => {
    const query = signal()
    readAs('held', () => howOf(query))
    expect(howOf(query)).toBe('held')
    expect(readAs('fresh', () => howOf(query))).toBe('held')
  })

  it('is the inner one of two, and the outer one again after it, also when the inner one fails', () => {
    const seen = readAs('fresh', () => {
      const inner = readAs('held', () => howOf(signal()))
      try {
        readAs('held', () => {
          throw new Error('no')
        })
      } catch {
        return [inner, howOf(signal())]
      }
      return []
    })
    expect(seen).toEqual(['held', 'fresh'])
    expect(howOf(signal())).toBe(null)
  })
})

describe('the queries that asked for an address', () => {
  it('are all of them, each once', () => {
    noteAsked('run?repo=o%2Fr&id=1', 'run(1)')
    noteAsked('run?repo=o%2Fr&id=1', 'runFailures(1)')
    noteAsked('run?repo=o%2Fr&id=1', 'run(1)')
    expect([...askersOf('run?repo=o%2Fr&id=1')]).toEqual(['run(1)', 'runFailures(1)'])
    expect(askersOf('run?repo=o%2Fr&id=2').size).toBe(0)
  })

  it('are forgotten oldest first, so that a page left open for days does not grow', () => {
    noteAsked('old', 'a')
    noteAsked('kept', 'b')
    for (let i = 0; i < MOST_ADDRESSES - 1; i += 1) {
      noteAsked(`pr?number=${i}`, 'c')
      noteAsked('kept', 'b')
    }
    expect(askersOf('old').size).toBe(0)
    expect(askersOf('kept').size).toBe(1)
    expect(askersOf(`pr?number=${MOST_ADDRESSES - 2}`).size).toBe(1)
  })
})
