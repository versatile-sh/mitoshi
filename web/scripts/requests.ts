import { relative } from 'node:path'
import {
  isIdentifier,
  isObjectLiteralExpression,
  isPropertyAssignment,
  isSpreadAssignment,
  type Node,
  type ObjectLiteralExpression,
} from 'typescript/ast'
import { API, type Checker, type Type } from 'typescript/sync'

/** One request of the app: where it can go, or null when only its caller knows that; the parameters it can send; and the numbers it always sends. */
export type AppRequest = {
  file: string
  paths: readonly string[] | null
  names: readonly string[]
  numbers: Readonly<Record<string, number>>
}

const eachOf = (type: Type): readonly Type[] =>
  type.isUnionType() ? type.getTypes().flatMap(eachOf) : [type]

const literalOf = (type: Type): unknown => ('value' in type ? type.value : undefined)

const partsOf = (object: ObjectLiteralExpression): ReadonlyMap<string, Node> =>
  new Map(
    object.properties.flatMap((p): [string, Node][] => {
      if (isSpreadAssignment(p) || !isIdentifier(p.name)) return []
      return [[p.name.text, isPropertyAssignment(p) ? p.initializer : p.name]]
    }),
  )

const requestOf = (checker: Checker, file: string, object: ObjectLiteralExpression): AppRequest[] => {
  const parts = partsOf(object)
  const path = parts.get('path')
  const params = parts.get('params')
  const method = parts.get('method')
  if (!path || !params || (method && literalOf(checker.getTypeAtLocation(method)) !== 'GET')) return []
  const paths = eachOf(checker.getTypeAtLocation(path)).map(literalOf)
  const names = eachOf(checker.getTypeAtLocation(params)).flatMap((t) => t.getProperties().map((s) => s.name))
  const given = isObjectLiteralExpression(params) ? [...partsOf(params)] : []
  const numbers = given.flatMap(([name, value]) => {
    const n = literalOf(checker.getTypeAtLocation(value))
    return typeof n === 'number' ? [[name, n] as const] : []
  })
  return [
    {
      file,
      paths: paths.every((p) => typeof p === 'string') ? paths : null,
      names: [...new Set(names)],
      numbers: Object.fromEntries(numbers),
    },
  ]
}

/** Every object of the app that has a `path` and `params`, which is how each request to the server is written, except those that change something. */
export const requestsOf = (web: string): AppRequest[] => {
  const api = new API({ cwd: web })
  try {
    const [project] = api.createSnapshot({ openProjects: [`${web}/tsconfig.json`] }).getProjects()
    if (!project) return []
    const { program, checker } = project
    const found: AppRequest[] = []
    const visit = (node: Node, file: string): void => {
      if (isObjectLiteralExpression(node)) found.push(...requestOf(checker, file, node))
      node.forEachChild((child) => visit(child, file))
    }
    for (const name of program.getRootFileNames()) {
      if (/\.(test|stories)\.tsx?$/.test(name)) continue
      const source = program.getSourceFile(name)
      if (source) visit(source, relative(web, name))
    }
    return found
  } finally {
    api.close()
  }
}
