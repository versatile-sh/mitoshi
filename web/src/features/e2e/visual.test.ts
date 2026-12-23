import { describe, expect, it } from 'vite-plus/test'
import { attempt, media } from './testData'
import type { E2EError } from './types'
import { pictureName, visualOf } from './visual'

const failedWith = (message: string): E2EError => ({ message, stack: '', snippet: '', file: '', line: 0 })

const failed = (message = '') =>
  attempt({ status: 'failed', errors: message ? [failedWith(message)] : [], media: [] })

const shared = [
  media({ id: 'e', group: 'wide', role: 'expected' }),
  media({ id: 'd', group: 'wide', role: 'diff', composite: true }),
]

const SNAPSHOT = 'Image was 0.63% different from saved snapshot with 1372 different pixels.'

describe('visualOf', () => {
  it('gives the comparisons of the attempt itself, and nothing to say', () => {
    const own = { ...failed(SNAPSHOT), media: [media({ group: 'home', role: 'actual' })] }
    expect(visualOf('cypress', own, shared)).toMatchObject({ list: [{ id: 'home' }], note: '' })
  })

  it('gives those of the file when the test that made them is not known, and says so', () => {
    const got = visualOf('cypress', failed(SNAPSHOT), shared)
    expect(got.list.map((c) => c.id)).toEqual(['wide'])
    expect(got.note).toBe('The report does not say which test of this file made these pictures.')
    expect(visualOf('cypress', failed(), shared).list).toHaveLength(1)
  })

  it('never offers them to a test that passed or failed for another reason', () => {
    expect(visualOf('cypress', attempt({ status: 'passed', errors: [], media: [] }), shared).list).toEqual([])
    expect(visualOf('cypress', failed('Timed out retrying after 4000ms'), shared)).toEqual({
      list: [],
      note: '',
    })
  })

  it.each([
    [SNAPSHOT, 'cypress/snapshots'],
    ["The 'home' image is different. Threshold limit of '0' exceeded: '0.04'", 'cypress/snapshots'],
    ['Image difference greater than threshold: 0', 'cypress-image-diff-screenshots'],
    [
      'Image diff factor (0.013%) is bigger than maximum threshold option 0.01.',
      'the __image_snapshots__ folders beside the specs',
    ],
  ])('names the folder to upload when no picture came: %s', (message, folder) => {
    expect(visualOf('cypress', failed(message), []).note).toBe(
      `The pictures of this check are not in the artifacts of the run. Upload ${folder} with the results.`,
    )
  })

  it('gives no advice when the error does not tell a picture check, or the tool is another one', () => {
    expect(visualOf('cypress', failed('The image is different'), []).note).toBe('')
    expect(visualOf('playwright', failed(SNAPSHOT), []).note).toBe('')
  })
})

describe('pictureName', () => {
  it('is said only when it tells more than the title of the test', () => {
    expect(pictureName('top-banner', ['Home page', 'looks right'])).toBe('top-banner')
    expect(pictureName('matches', ['Home page', 'matches'])).toBe('')
    expect(pictureName('Home page matches #0', ['Home page', 'matches'])).toBe('')
  })
})
