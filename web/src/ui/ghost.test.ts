import { describe, expect, it } from 'vite-plus/test'
import { cutTo } from './ghost'

const pane = { top: 100, left: 50, right: 450, bottom: 500 }

describe('cutTo', () => {
  it('leaves a box inside the pane whole', () => {
    expect(cutTo({ top: 120, left: 60, right: 400, bottom: 300 }, pane)).toBe('')
  })

  it('cuts every side that stands out', () => {
    expect(cutTo({ top: 80, left: 40, right: 470, bottom: 540 }, pane)).toBe('inset(20px 20px 40px 10px)')
  })

  it('says when nothing of the box shows', () => {
    expect(cutTo({ top: 510, left: 60, right: 400, bottom: 700 }, pane)).toBeNull()
    expect(cutTo({ top: 0, left: 60, right: 400, bottom: 100 }, pane)).toBeNull()
  })
})
