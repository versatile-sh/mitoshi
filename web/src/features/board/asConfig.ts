import { sharesOf, type Node, type Share } from '../../lib/board'
import { isFigure } from './known'

const PLAIN = /^[a-z][a-z0-9_-]*$/
const REPO = /^[A-Za-z][\w.-]*\/[\w.-]+$/
const SPOKEN = new Set(['true', 'false', 'null', 'yes', 'no', 'on', 'off', 'y', 'n'])

const written = (v: string): string =>
  (PLAIN.test(v) && !SPOKEN.has(v)) || REPO.test(v) ? v : JSON.stringify(v)

const plainId = (id: string, panel: string): string => {
  const usual = panel.replace(':', '-')
  return (id.replace(/-\d+$/, '') === usual ? usual : id).replaceAll(/[^a-z0-9_-]+/g, '-').slice(0, 36)
}

const named = (shares: readonly Share[], taken: Set<string>): Share[] =>
  shares.map((s) => {
    if (s.stack) return { ...s, stack: named(s.stack, taken) }
    const name = plainId(s.id, s.panel)
    let id = name
    for (let i = 2; taken.has(id); i += 1) id = `${name}-${i}`
    taken.add(id)
    return { ...s, id }
  })

const linesOf = (s: Share, indent: string): string[] => {
  const height = s.height === undefined ? [] : [`height: ${s.height}`]
  if (!s.stack) {
    const repo = s.repo ? [`repo: ${written(s.repo)}`] : []
    const span = s.span === 12 ? [] : [`span: ${s.span}`]
    const all = [`id: ${written(s.id)}`, `type: ${written(s.panel)}`, ...repo, ...span, ...height]
    return [`${indent}- { ${all.join(', ')} }`]
  }
  const inside = s.stack.flatMap((c) => linesOf(c, `${indent}    `))
  return [
    `${indent}- span: ${s.span}`,
    ...height.map((h) => `${indent}  ${h}`),
    `${indent}  stack:`,
    ...inside,
  ]
}

/** A board as the part of `mitoshi.yaml` that gives it to everybody: widths in twelfths, heights in percent. */
export const configOf = (root: Node): string =>
  [
    'dashboard:',
    '  panels:',
    ...named(sharesOf(root, isFigure), new Set()).flatMap((s) => linesOf(s, '    ')),
    '',
  ].join('\n')
