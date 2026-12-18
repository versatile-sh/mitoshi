import { describe, expect, it } from 'vite-plus/test'
import { createScrollBook, scrollIdentity } from './scroll'

describe('scrollIdentity', () => {
  it('is the path and the tab, so a selection inside a tab keeps the scroll', () => {
    expect(scrollIdentity('#/run/o/r/1/1?tab=jobs&job=5')).toBe('run/o/r/1/1?tab=jobs')
    expect(scrollIdentity('#/run/o/r/1/1?tab=jobs&job=7')).toBe('run/o/r/1/1?tab=jobs')
    expect(scrollIdentity('#/run/o/r/1/1?tab=insights')).toBe('run/o/r/1/1?tab=insights')
  })
  it('tells two pages apart', () => {
    expect(scrollIdentity('#/r/o/r/pipelines')).not.toBe(scrollIdentity('#/r/o/r/prs'))
    expect(scrollIdentity('#/')).toBe('')
  })
})

describe('createScrollBook', () => {
  it('opens a new page at the top', () => {
    const book = createScrollBook()
    expect(book.visit('a', 'home', 0)).toBe(0)
    book.record(480)
    expect(book.visit('b', 'run/1', 480)).toBe(0)
  })

  it('returns to where a page was left on back and forward', () => {
    const book = createScrollBook()
    book.visit('a', 'home', 0)
    book.record(480)
    book.visit('b', 'run/1', 480)
    book.record(120)
    expect(book.visit('a', 'home', 120)).toBe(480)
    expect(book.visit('b', 'run/1', 480)).toBe(120)
  })

  it('keeps the scroll while a selection changes inside the same page', () => {
    const book = createScrollBook()
    book.visit('a', 'run/1?tab=jobs', 0)
    book.record(300)
    expect(book.visit('b', 'run/1?tab=jobs', 300)).toBeNull()
    book.record(310)
    expect(book.visit('a', 'run/1?tab=jobs', 310)).toBe(300)
  })

  it('opens the page of another tab at the top', () => {
    const book = createScrollBook()
    book.visit('a', 'run/1?tab=jobs', 0)
    book.record(300)
    expect(book.visit('b', 'run/1?tab=insights', 300)).toBe(0)
  })
})
