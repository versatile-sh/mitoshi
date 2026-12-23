const cut = (text: string, at: RegExp): string[] => {
  const parts = ['']
  let depth = 0
  for (const c of text) {
    if (c === '(') depth += 1
    if (c === ')') depth -= 1
    if (depth === 0 && at.test(c)) parts.push('')
    else parts[parts.length - 1] += c
  }
  return parts.map((p) => p.trim()).filter(Boolean)
}

const LIST = /:(is|where|not|has)\(((?:[^()]|\((?:[^()]|\([^()]*\))*\))*)\)/g

/** The selectors of a list, one by one. */
export const oneByOne = (list: string): string[] => cut(list, /,/)

/** The parts of a selector from the outside in; what a rule changes is the last one. */
export const partsOf = (selector: string): string[] => cut(selector, /[\s>+~]/)

/** Whether what a rule changes has no class, id, tag or attribute in its selector, so that a change of a part before it is looked for in every element there. */
export const namesNothing = (selector: string): boolean => {
  const lists: string[] = []
  const own = (partsOf(selector).at(-1) ?? '').replace(LIST, (_, kind: string, list: string) => {
    if (kind === 'is' || kind === 'where') lists.push(list)
    return ''
  })
  if (/[\w[]/.test(own.replace(/::?[\w-]+(?:\([^()]*\))?/g, ''))) return false
  return !lists.some((list) => oneByOne(list).every((one) => !namesNothing(one)))
}
