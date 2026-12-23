const KEY = /(?:^|\s)([A-Za-z_]+)=/g

const bare = (value: string): string => {
  if (!/^".*"$/s.test(value)) return value
  try {
    const said: unknown = JSON.parse(value)
    return typeof said === 'string' ? said : value
  } catch {
    return value.slice(1, -1)
  }
}

export type Detail = {
  /** What stands before the first name, such as `allow` or the settings that changed. */
  head: string
  fields: Readonly<Record<string, string>>
}

/** Takes the detail of an event apart: `allow rule=x reason=y` gives a head and its named values. A value may hold spaces, and ends where the next name begins. */
export const readDetail = (detail = ''): Detail => {
  const marks = [...detail.matchAll(KEY)]
  return {
    head: detail.slice(0, marks[0]?.index).trim(),
    fields: Object.fromEntries(
      marks.map((m, i) => [
        m[1] ?? '',
        bare(detail.slice(m.index + m[0].length, marks[i + 1]?.index).trim()),
      ]),
    ),
  }
}
