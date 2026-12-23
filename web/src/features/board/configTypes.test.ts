import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vite-plus/test'
import { panels } from './catalog'
import { panelOf } from './known'
import { panelOfType } from './usual'

type Schema = { $defs: { panel: { properties: { type: { anyOf: { enum?: string[] }[] } } } } }

const DOCS = join(import.meta.dirname, '../../../../docs')

const namesIn = (page: string): Record<string, string> => {
  const text = readFileSync(join(DOCS, page), 'utf8')
  const part = text.slice(text.indexOf('### dashboard.panels'))
  return Object.fromEntries(
    [...part.matchAll(/`([a-z0-9-]+)` \(([^)]+)\)/g)].map(([, id = '', title = '']) => [id, title]),
  )
}

const typesOfConfig = (): string[] => {
  const file = join(DOCS, 'config.schema.json')
  const schema: Schema = JSON.parse(readFileSync(file, 'utf8'))
  return schema.$defs.panel.properties.type.anyOf.flatMap((one) => one.enum ?? [])
}

describe('the types of a panel in the configuration', () => {
  it('are the panels of the gallery and the names from before it', () => {
    const before = ['runs', 'trend', 'repos', 'prs', 'findings', 'stat']
    const all = new Set([...before, ...Object.keys(panels)])
    expect(typesOfConfig().toSorted()).toEqual([...all].toSorted())
  })

  it('have the names of the gallery in the reference, in both languages', () => {
    const names = Object.fromEntries(Object.entries(panels).map(([id, { title }]) => [id, title]))
    expect(namesIn('CONFIG.md')).toMatchObject(names)
    expect(namesIn('pt-br/CONFIG.md')).toMatchObject(names)
  })

  it('each mean a panel that can be drawn', () => {
    for (const type of typesOfConfig()) expect(panelOf(panelOfType(type)), type).toBeDefined()
  })
})
