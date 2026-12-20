const FENCE = /^```/

/** The description without HTML comments (pull request templates leave them); fenced code keeps every character. */
export const prepareBody = (src: string): string => {
  const out: string[] = []
  let code = false
  let comment = false
  for (const line of src.replace(/\r\n?/g, '\n').split('\n')) {
    if (!comment && FENCE.test(line.trim())) {
      code = !code
      out.push(line)
      continue
    }
    if (code) {
      out.push(line)
      continue
    }
    let rest = line
    let kept = ''
    let touched = comment
    while (rest !== '') {
      if (comment) {
        const end = rest.indexOf('-->')
        if (end === -1) {
          rest = ''
          break
        }
        rest = rest.slice(end + 3)
        comment = false
        continue
      }
      const start = rest.indexOf('<!--')
      if (start === -1) {
        kept += rest
        break
      }
      kept += rest.slice(0, start)
      rest = rest.slice(start + 4)
      comment = true
      touched = true
    }
    if (kept.trim() !== '' || !touched) out.push(kept)
  }
  return out.join('\n').replace(/\n{3,}/g, '\n\n').trim()
}

const TAG = /<\/?[a-zA-Z][\w-]*(?:\s[^<>]*)?\/?>/g

/** Text with HTML tags removed and their inner text kept, so markup in a description reads as words and never renders. */
export const stripTags = (text: string): string => text.replace(TAG, '')

/** A task list item (`[ ]` or `[x]` first), or null for a plain item. */
export const taskOf = (text: string): { done: boolean; rest: string } | null => {
  const m = /^\[( |x|X)\]\s+/.exec(text)
  return m ? { done: m[1] !== ' ', rest: text.slice(m[0].length) } : null
}
