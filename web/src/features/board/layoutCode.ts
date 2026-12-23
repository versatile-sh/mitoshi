import { isSplit, panesOf, readBoard, type Node, type Pane } from '../../lib/board'

const BETWEEN = '*'
const ABOUT = '_'
const LONGEST = 6000
const SPLIT = /^([cr])([2-9]|[12]\d)$/
const SIZE = /^(f?)(t?)([1-9]\d{0,2}|1000)$/

const wordsOf = (n: Node): string[] =>
  isSplit(n)
    ? [
        `${n.dir === 'row' ? 'r' : 'c'}${n.parts.length}`,
        ...n.parts.flatMap((p) => [
          `${!isSplit(p) && p.folded ? 'f' : ''}${p.tall ? 't' : ''}${Math.max(1, Math.round(p.size * 1000))}`,
          ...wordsOf(p),
        ]),
      ]
    : [n.panel, ...(n.repo ? [ABOUT, ...n.repo.split('/')] : [])]

/** A board as one short word for an address, such as `r2*500*cost*500*wait`: each split says how many parts it has, each part its size in thousandths and what stands there. */
export const codeOf = (root: Node): string => wordsOf(root).join(BETWEEN)

const panelsIn = (n: Node): string =>
  panesOf(n)
    .map((p) => `${p.panel} ${p.repo ?? ''}`)
    .join()

/** The board that such a word stands for, or null when something of it is missing, is too much or cannot be on a board: nobody is to take half of a dashboard for the one that was sent. */
export const boardOfCode = (code: string): Node | null => {
  const words = code.length > LONGEST ? [] : code.split(BETWEEN)
  const times = new Map<string, number>()
  let at = 0
  const next = (): string => words[at++] ?? ''
  const paneOf = (panel: string, size: number, isFolded: boolean): Pane => {
    const name = panel.replace(':', '-').slice(0, 40)
    const time = (times.get(name) ?? 0) + 1
    times.set(name, time)
    const isHeld = words[at] === ABOUT
    if (isHeld) at += 1
    const repo = isHeld ? { repo: `${next()}/${next()}` } : {}
    return { id: `${name}-${time}`, panel, size, ...repo, ...(isFolded ? { folded: true } : {}) }
  }
  const nodeOf = (size: number, isFolded: boolean): Node | null => {
    const word = next()
    const split = SPLIT.exec(word)
    if (!split) return paneOf(word, size, isFolded)
    const parts: Node[] = []
    while (parts.length < Number(split[2])) {
      const [, folded, tall, share] = SIZE.exec(next()) ?? []
      const part = share === undefined ? null : nodeOf(Number(share) / 1000, folded === 'f')
      if (!part) return null
      parts.push(tall ? { ...part, tall: true } : part)
    }
    return { dir: split[1] === 'r' ? 'row' : 'column', size, parts }
  }
  const tree = nodeOf(1, false)
  const board = tree && at === words.length ? readBoard(tree) : null
  return tree && board && panelsIn(tree) === panelsIn(board) ? board : null
}
