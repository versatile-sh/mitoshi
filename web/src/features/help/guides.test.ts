import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { beforeAll, describe, expect, it } from 'vite-plus/test'
import { bundledSlugs, guideFor, GUIDES, loadGuide } from './guides'
import { linesOf, linkTarget, parseMarkdown, placeNamed, textOf, type Block, type Inline } from './markdown'
import { PAGE_HELP, type HelpKey } from './pageHelp'
import { navPage } from '../../shell/nav'
import { PAGE_KEYS } from '../../shell/shortcuts'

const linksIn = (nodes: readonly Inline[]): string[] =>
  nodes.flatMap((n) => {
    if (n.t === 'link') return [n.href, ...linksIn(n.c)]
    return n.t === 'strong' || n.t === 'em' ? linksIn(n.c) : []
  })

const PROJECT = 'https://github.com/versatile-sh/mitoshi/blob/main/'

const isInProject = (href: string): boolean =>
  existsSync(new URL(`../../../../${href.slice(PROJECT.length).split('#')[0]}`, import.meta.url))

type Lead = { guide: string; at?: string | undefined }

const LEADS = [
  /docsAction\(\s*'guide\/([\w-]+)\.md',\s*'[^']*'(?:,\s*'#([\w/-]+)')?/g,
  /guide: '([\w-]+)'(?:,\s*(?:anchor|at): '([\w/-]+)')?/g,
  /slug: '([\w-]+)'(?:,\s*at: '([\w/-]+)')?/g,
  /<GuideLink slug="([\w-]+)"(?: at="([\w/-]+)")?/g,
]

const leadsIn = (text: string): Lead[] =>
  LEADS.flatMap((lead) => [...text.matchAll(lead)].map(([, guide = '', at]) => ({ guide, at })))

const SRC = new URL('../../', import.meta.url)

const sources = (): Map<string, string> =>
  new Map(
    readdirSync(SRC, { recursive: true, encoding: 'utf8' })
      .filter((file) => /\.tsx?$/.test(file) && !/\.test\.|features.help/.test(file))
      .map((file) => [file, readFileSync(new URL(file, SRC), 'utf8')]),
  )

const pages = Object.keys(PAGE_HELP).filter((page): page is HelpKey => page in PAGE_HELP)

describe('guides', () => {
  const guides = new Map<string, Block[]>()

  beforeAll(async () => {
    await Promise.all(GUIDES.map(async ({ slug }) => guides.set(slug, parseMarkdown(await loadGuide(slug)))))
  })

  const hasChapter = (slug: string, id: string | null): boolean =>
    guides.get(slug)?.some((b) => id === null || (b.t === 'heading' && b.id === id)) ?? false

  const hasPlace = ({ guide, at }: Lead): boolean => {
    const blocks = guides.get(guide)
    return blocks !== undefined && (at === undefined || placeNamed(blocks, at) !== null)
  }

  it('lists every guide once', () => {
    const slugs = GUIDES.map((g) => g.slug)
    expect(new Set(slugs).size).toBe(slugs.length)
  })

  it('calls each guide by its first heading, which its text does not repeat', () => {
    const other = GUIDES.filter(({ slug, title }) => {
      const [first] = guides.get(slug) ?? []
      return first?.t !== 'heading' || first.level !== 1 || !textOf(first.c).startsWith(title)
    })
    expect(other.map(({ slug }) => slug)).toEqual([])
  })

  it('keeps the guides of one subject together, so that the list names it once', () => {
    const subjects = GUIDES.map((g) => g.group).filter((group, i, all) => group !== all[i - 1])
    expect(new Set(subjects).size).toBe(subjects.length)
  })

  it('names each key that opens a page beside the page it opens', async () => {
    const portal = await loadGuide('03-the-portal')
    const keys = Object.entries(PAGE_KEYS).map(([key, page]) => `\`${key}\` ${navPage(page)?.label}`)
    expect(keys.filter((key) => !portal.includes(key))).toEqual([])
  })

  it('has the place that Help offers on every page', () => {
    const lost = pages.filter((page) => !hasPlace(guideFor(page)))
    expect(lost).toEqual([])
  })

  it('has the place that every button and every empty panel leads to', () => {
    const leads = [...sources()].flatMap(([file, text]) =>
      leadsIn(text).map((to) => ({ from: `${file} to ${to.guide}#${to.at ?? ''}`, found: hasPlace(to) })),
    )
    expect(leads.length).toBeGreaterThan(12)
    expect(leads.filter(({ found }) => !found)).toEqual([])
  })

  it('bundles exactly the pages the drawer lists, so a renamed doc fails here and not in production', () => {
    expect(bundledSlugs().toSorted()).toEqual(GUIDES.map((g) => g.slug).toSorted())
    expect(bundledSlugs()).toHaveLength(33)
  })

  it('has no link that leads nowhere', () => {
    const dead = [...guides].flatMap(([slug, blocks]) =>
      blocks
        .flatMap(linesOf)
        .flatMap(linksIn)
        .filter((href) => {
          const to = linkTarget(href)
          if (to.kind === 'none') return true
          if (to.kind === 'anchor') return !hasChapter(slug, to.id)
          if (to.kind === 'guide') return !hasChapter(to.slug, to.anchor)
          return to.href.startsWith(PROJECT) && !isInProject(to.href)
        })
        .map((href) => `${slug}: ${href}`),
    )
    expect(dead).toEqual([])
  })
})
