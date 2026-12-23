import { describe, expect, it } from 'vite-plus/test'
import { mayHaveScript, stepCommand, type LoggedStep } from './stepCommand'

const clock = (second: number): string => `2026-12-22T16:21:${String(second).padStart(2, '0')}`

const at = (second: number, lines: string[]): string[] =>
  lines.map((line) => `${clock(second)}.5000000Z ${line}`)

const script = (second: number, lines: string[]): string[] =>
  at(second, [
    `##[group]Run ${lines[0] ?? ''}`,
    ...lines.map((line) => `\u001b[36;1m${line}\u001b[0m`),
    'shell: /usr/bin/bash -e {0}',
    'env:',
    '  CI: true',
    '##[endgroup]',
    'output of the step',
  ])

const action = (second: number, name: string): string[] =>
  at(second, [`##[group]Run ${name}`, 'with:', '  fetch-depth: 1', '##[endgroup]'])

const step = (
  number: number,
  name: string,
  from: number,
  to: number,
  conclusion: 'success' | 'skipped' = 'success',
): LoggedStep => ({
  number,
  name,
  conclusion,
  started_at: `${clock(from)}Z`,
  completed_at: `${clock(to)}Z`,
})

const CHECKOUT = 'actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1'

const steps: LoggedStep[] = [
  step(1, 'Set up job', 0, 1),
  step(2, `Run ${CHECKOUT}`, 1, 2),
  step(3, 'Run ./.github/actions/web-setup', 2, 4),
  step(4, 'Typecheck', 4, 5),
  step(5, 'Unit tests', 5, 9),
  step(6, 'Upload the report', 9, 9, 'skipped'),
  step(12, `Post Run ${CHECKOUT}`, 9, 9),
  step(13, 'Complete job', 9, 9),
]

const lines = [
  ...at(0, ['##[group]Runner Image', 'Image: ubuntu-24.04', '##[endgroup]']),
  ...action(1, CHECKOUT),
  ...at(2, ['##[group]Run ./.github/actions/web-setup', '##[endgroup]']),
  ...at(2, ['##[start-action display=Enable pnpm;id=__self.__run]']),
  ...script(3, ['corepack enable']),
  ...at(3, ['##[end-action id=__self.__run;outcome=success]']),
  ...script(4, ['pnpm typecheck']),
  ...script(5, ['set -o pipefail', 'pnpm test 2>&1 |', '\ttee vitest.log']),
]
const log = lines.join('\n')

describe('stepCommand', () => {
  it('reads the script of a step that has a name of its own', () => {
    expect(stepCommand(log, steps, 4)).toEqual({ kind: 'command', text: 'pnpm typecheck' })
  })

  it('keeps every line of a long script as it was written', () => {
    expect(stepCommand(log, steps, 5)).toEqual({
      kind: 'command',
      text: 'set -o pipefail\npnpm test 2>&1 |\n\ttee vitest.log',
    })
  })

  it('says that an action has no command, one of the repository too', () => {
    expect(stepCommand(log, steps, 2)).toEqual({ kind: 'action', name: CHECKOUT })
    expect(stepCommand(log, steps, 3)).toEqual({ kind: 'action', name: './.github/actions/web-setup' })
  })

  it('knows an action that gets only variables', () => {
    const only = at(1, ['##[group]Run ./action/report', 'env:', '  CI: true', '##[endgroup]']).join('\n')
    expect(stepCommand(only, [step(1, 'Report', 1, 2)], 1)).toEqual({
      kind: 'action',
      name: './action/report',
    })
  })

  it('takes a script of the repository for a command', () => {
    expect(stepCommand(script(1, ['./notify.sh']).join('\n'), [step(1, 'Tell the team', 1, 2)], 1)).toEqual({
      kind: 'command',
      text: './notify.sh',
    })
  })

  it('finds the step by its time when the start of the log is missing', () => {
    const tail = lines.slice(10).join('\n')
    expect(stepCommand(tail, steps, 5)).toMatchObject({ kind: 'command' })
    expect(stepCommand(tail, steps, 2)).toEqual({ kind: 'unknown' })
  })

  it('takes a group that has the name of the step', () => {
    const named = at(4, ['##[group]Build the site', 'pnpm build', '##[endgroup]']).join('\n')
    expect(stepCommand(named, [step(1, 'Set up job', 0, 1), step(2, 'Build the site', 4, 6)], 2)).toEqual({
      kind: 'command',
      text: 'pnpm build',
    })
  })

  it('keeps two steps with the same name apart', () => {
    const twice = [...script(1, ['make']), ...script(2, ['make', 'make install'])].join('\n')
    const both = [step(1, 'Run make', 1, 2), step(2, 'Run make', 2, 3)]
    expect(stepCommand(twice, both, 1)).toEqual({ kind: 'command', text: 'make' })
    expect(stepCommand(twice, both, 2)).toEqual({ kind: 'command', text: 'make\nmake install' })
  })

  it('tells a step whose name starts with Post from the end of another step', () => {
    const posted = [...script(1, ['make']), ...script(2, ['./notify.sh'])].join('\n')
    expect(stepCommand(posted, [step(1, 'Build', 1, 2), step(2, 'Post the result', 2, 3)], 2)).toEqual({
      kind: 'command',
      text: './notify.sh',
    })
  })

  it('says nothing for a skipped step, an unknown one and an empty log', () => {
    expect(stepCommand(log, steps, 6)).toEqual({ kind: 'unknown' })
    expect(stepCommand(log, steps, 99)).toEqual({ kind: 'unknown' })
    expect(stepCommand('', steps, 4)).toEqual({ kind: 'unknown' })
  })
})

const ran = (name: string, conclusion: 'success' | 'skipped' = 'success') =>
  mayHaveScript({ name, status: 'completed', conclusion }, [{ name: 'Build' }, { name }])

describe('mayHaveScript', () => {
  it('takes a step that ran and is named by its author or after its script', () => {
    expect(ran('Build the site')).toBe(true)
    expect(ran('Run ./deploy.sh')).toBe(true)
    expect(ran('Run pnpm test')).toBe(true)
  })

  it('leaves out an action, the steps of GitHub itself and what did not run', () => {
    expect(ran('Run actions/checkout@v5')).toBe(false)
    expect(ran('Run ./.github/actions/web-setup')).toBe(false)
    expect(ran('Set up job')).toBe(false)
    expect(ran('Post Build')).toBe(false)
    expect(ran('Build the site', 'skipped')).toBe(false)
  })
})
