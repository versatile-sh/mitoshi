type Head = { text: string; className: string; ranks: boolean }

const headsOf = (out: string): Head[] =>
  [...out.matchAll(/<th([^>]*)>(.*?)<\/th>/gs)].map(([, attrs = '', inner = '']) => ({
    text: inner.replaceAll(/<[^>]+>/g, '').trim(),
    className: /class="([^"]*)"/.exec(attrs)?.[1] ?? '',
    ranks: inner.includes('<svg'),
  }))

/** The figure that orders a drawn list, when it stands last and shows at every width; otherwise what is wrong with it. */
export const rankOf = (out: string): string => {
  const heads = headsOf(out).filter((h) => h.text !== '')
  const ranks = heads.filter((h) => h.ranks)
  const last = heads.at(-1)
  if (ranks.length !== 1) return `${ranks.length} heads have the arrow of the order`
  if (!last?.ranks) return `${ranks[0]?.text} orders the list, but ${last?.text} stands last`
  return /\be2e-opt-/.test(last.className) ? `${last.text} is left out where the list is narrow` : last.text
}
