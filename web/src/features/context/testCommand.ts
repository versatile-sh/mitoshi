import { own } from '../../lib/own'

/** What a command needs to know of a test; `line` is 0 when the report has none. */
export type TestPlace = {
  framework: string
  spec: string
  project: string
  title_path: readonly string[]
  line: number
}

/** A command for a shell. `runs` is `file` for the tools that cannot pick one test of a file. */
export type TestCommand = { text: string; runs: 'test' | 'file' }

const PLAIN = /^[\w@%+=:,./-]+$/

const quoted = (word: string): string =>
  PLAIN.test(word) ? word : `'${word.replaceAll("'", String.raw`'\''`)}'`

const shell = (...words: string[]): string => words.map(quoted).join(' ')

const literal = (text: string): string => text.replaceAll(/[\\^$.*+?()[\]{}|]/g, String.raw`\$&`)

const isWhole = ({ title_path: [first, ...rest] }: TestPlace): boolean =>
  first === undefined || (rest.length === 0 && /^\(.*\)$/.test(first))

const full = (t: TestPlace): string => t.title_path.join(' ')

const one = (...words: string[]): TestCommand => ({ text: shell(...words), runs: 'test' })

const file = (...words: string[]): TestCommand => ({ text: shell(...words), runs: 'file' })

const go = (t: TestPlace): TestCommand => {
  if (isWhole(t)) return file('go', 'test', t.spec)
  const name = t.title_path.join('/')
  const pattern = name
    .split('/')
    .map((part) => `^${literal(part)}$`)
    .join('/')
  return one('go', 'test', t.spec, '-run', pattern)
}

const pytest = (t: TestPlace): TestCommand => {
  const classes = t.title_path.slice(0, -1).flatMap((c) => c.split('.'))
  return one('pytest', [t.spec, ...classes, t.title_path.at(-1) ?? ''].join('::'))
}

const playwright = (t: TestPlace): TestCommand => {
  const project = t.project ? [`--project=${t.project}`] : []
  return t.line > 0
    ? one('npx', 'playwright', 'test', `${t.spec}:${t.line}`, ...project)
    : one('npx', 'playwright', 'test', t.spec, ...project, '-g', literal(full(t)))
}

const unitTests = /(^|::)tests?($|::)/

const named = (text: string): string => text.replaceAll(/[\\),]/g, String.raw`\$&`)

const rust = (t: TestPlace): TestCommand => {
  const name = t.title_path.join('::')
  if (t.spec === '' || unitTests.test(t.spec))
    return one('cargo', 'test', [t.spec, name].filter(Boolean).join('::'), '--', '--exact')
  return one('cargo', 'nextest', 'run', '-E', `binary_id(=${named(t.spec)}) & test(=${named(name)})`)
}

const dotnet = (t: TestPlace): TestCommand => {
  const method = (t.title_path.at(-1) ?? '').replace(/\(.*$/s, '')
  return one('dotnet', 'test', '--filter', `FullyQualifiedName=${t.spec}.${method}`)
}

const java = (t: TestPlace): TestCommand => {
  const nested = [t.spec, ...t.title_path.slice(0, -1)].join('$')
  const title = t.title_path.at(-1) ?? ''
  if (title.startsWith('[')) return file('./gradlew', 'test', '--tests', nested)
  if (title.endsWith('()')) return one('./gradlew', 'test', '--tests', `${nested}.${title.slice(0, -2)}`)
  return one('mvn', 'test', `-Dtest=${nested}#${title.replace(/[([].*$/s, '')}`)
}

const makers: Readonly<Record<string, (t: TestPlace) => TestCommand | null>> = {
  playwright,
  go,
  pytest,
  rust,
  dotnet,
  java,
  cypress: (t) => file('npx', 'cypress', 'run', '--spec', t.spec),
  jest: (t) => one('npx', 'jest', t.spec, '-t', `${literal(full(t))}$`),
  vitest: (t) => one('npx', 'vitest', 'run', t.spec, '-t', `${literal(full(t))}$`),
  node: (t) => one('node', '--test', `--test-name-pattern=${literal(full(t))}$`, t.spec),
  mocha: (t) => one('npx', 'mocha', t.spec, '--grep', `^${literal(full(t))}$`),
  bats: (t) => one('bats', t.spec, '--filter', `^${literal(full(t))}$`),
  rspec: (t) =>
    t.line > 0
      ? one('bundle', 'exec', 'rspec', `${t.spec}:${t.line}`)
      : one('bundle', 'exec', 'rspec', t.spec, '-e', full(t)),
  phpunit: (t) =>
    one(
      'vendor/bin/phpunit',
      '--filter',
      `/^${literal(`${t.spec}::${full(t)}`).replaceAll('/', String.raw`\/`)}$/`,
    ),
}

const wholes: Readonly<Record<string, (t: TestPlace) => TestCommand | null>> = {
  go,
  jest: (t) => file('npx', 'jest', t.spec),
  vitest: (t) => file('npx', 'vitest', 'run', t.spec),
}

/** The command that runs only this test in a checkout of its repository; null for a tool that has none or a report that does not name its file. */
export const testCommand = (t: TestPlace): TestCommand | null => {
  if ((t.spec === '' && t.framework !== 'rust') || t.spec.startsWith('-')) return null
  return (isWhole(t) ? own(wholes, t.framework) : own(makers, t.framework))?.(t) ?? null
}
