import { boxPath, INKS, type Area, type InkTone } from './ink'
import { MARKS } from './heldRows'
import { namesOfTicks } from './sight'
import { HALF, type Word } from './words'

const SVG = 'http://www.w3.org/2000/svg'

const OFF = 1.5

const write = (el: Element | null | undefined, name: string, value: string): void => {
  if (el && el.getAttribute(name) !== value) el.setAttribute(name, value)
}

/** The elements of a timeline that are written outside React, so that a zoom draws them again and nothing else. */
export type TimeInk = {
  paths: (paths: ReadonlyMap<InkTone, string>) => void
  path: (tone: InkTone, d: string) => void
  marks: (paths: ReadonlyMap<string, string>) => void
  words: (words: readonly Word[]) => void
  around: (box: Area | null) => void
  ticks: (ticks: readonly number[], at: (second: number) => number, end: number) => void
}

/** Where a word stands, without a transform: each of those is a layer of its own, which every change of the page would have to put together again. */
export const placeOfWord = ({ x, y, width }: Word): string =>
  `inline-size:${width}px;inset:${y - HALF}px auto auto ${x}px`

const pool = <E extends Element>(parent: Element | null, make: () => E): ((count: number) => E[]) => {
  const made: E[] = []
  return (count) => {
    while (made.length < count) {
      const el = make()
      parent?.append(el)
      made.push(el)
    }
    made.forEach((el, i) => el.toggleAttribute('hidden', i >= count))
    return made.slice(0, count)
  }
}

/** Finds the paths, the names of the steps and the ruler of one timeline. */
export const createTimeInk = (host: HTMLElement): TimeInk => {
  const inks = new Map(INKS.map((tone) => [tone, host.querySelector<SVGPathElement>(`[data-ink="${tone}"]`)]))
  const marks = new Map(MARKS.map((tone) => [tone, host.querySelector(`[data-mark="${tone}"]`)]))
  const notches = host.querySelector<SVGPathElement>('[data-notches]')
  const spans = pool(host.querySelector('[data-words]'), () => document.createElement('span'))
  const placed: string[] = []
  const line = host.querySelector<SVGRectElement>('[data-around]')
  const labels = pool(host.querySelector('[data-ticks]'), () => document.createElementNS(SVG, 'text'))
  return {
    paths: (paths) => {
      for (const [tone, el] of inks)
        if (tone !== 'rule' && tone !== 'now') write(el, 'd', paths.get(tone) ?? '')
    },
    path: (tone, d) => write(inks.get(tone), 'd', d),
    marks: (paths) => {
      for (const [tone, el] of marks) write(el, 'd', paths.get(tone) ?? '')
    },
    words: (words) => {
      spans(words.length).forEach((el, i) => {
        const word = words[i]
        if (!word) return
        if (el.textContent !== word.text) el.textContent = word.text
        write(el, 'class', `tl-word is-${word.tone}`)
        const place = placeOfWord(word)
        if (placed[i] !== place) el.style.cssText = place
        placed[i] = place
      })
    },
    around: (box) => {
      const { x, y, width, height } = box ?? { x: 0, y: 0, width: -OFF * 2, height: -OFF * 2 }
      write(line, 'x', String(x - OFF))
      write(line, 'y', String(y - OFF))
      write(line, 'width', String(width + OFF * 2))
      write(line, 'height', String(height + OFF * 2))
    },
    ticks: (ticks, at, end) => {
      write(notches, 'd', ticks.map((t) => boxPath(at(t), 0, 1, 10)).join(''))
      const names = namesOfTicks(ticks, at, end)
      labels(names.length).forEach((el, i) => {
        const name = names[i]
        if (!name) return
        if (el.textContent !== name.text) el.textContent = name.text
        write(el, 'text-anchor', name.anchor)
        write(el, 'x', String(name.x))
      })
    },
  }
}
