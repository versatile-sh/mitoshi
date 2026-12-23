import { describe, expect, it } from 'vite-plus/test'
import kit from './kit.css?raw'
import tokens from './tokens.css?raw'

type Vec = readonly [number, number, number]
type Matrix = readonly [Vec, Vec, Vec]

const KINDS = ['setup', 'checkout', 'cache', 'install', 'build', 'test', 'lint', 'upload'] as const

const THEMES = {
  light: { start: ":root,\n[data-theme='light'] {", end: "\n[data-theme='dark'] {" },
  dark: { start: "[data-theme='dark'] {", end: '' },
} as const

const PROTAN: Matrix = [
  [0.152286, 1.052583, -0.204868],
  [0.114503, 0.786281, 0.099216],
  [-0.003882, -0.048116, 1.051998],
]
const DEUTAN: Matrix = [
  [0.367322, 0.860646, -0.227968],
  [0.280085, 0.672501, 0.047413],
  [-0.01182, 0.04294, 0.968881],
]

const blockOf = (theme: keyof typeof THEMES): string => {
  const { start, end } = THEMES[theme]
  const from = tokens.indexOf(start)
  const to = end === '' ? tokens.length : tokens.indexOf(end, from)
  return tokens.slice(from, to)
}

const hexOf = (block: string, name: string): string => {
  const found = new RegExp(`${name}:\\s*(#[0-9a-fA-F]{6})\\s*;`).exec(block)
  if (!found?.[1]) throw new Error(`${name} is not a hex token`)
  return found[1]
}

const channel = (hex: string, at: number): number => {
  const c = Number.parseInt(hex.slice(at, at + 2), 16) / 255
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
}

const linear = (hex: string): Vec => [channel(hex, 1), channel(hex, 3), channel(hex, 5)]

const apply = (m: Matrix, v: Vec): Vec => {
  const row = (r: Vec): number => Math.min(1, Math.max(0, r[0] * v[0] + r[1] * v[1] + r[2] * v[2]))
  return [row(m[0]), row(m[1]), row(m[2])]
}

const oklab = ([r, g, b]: Vec): Vec => {
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b)
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b)
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ]
}

const distance = (a: Vec, b: Vec): number => {
  const x = oklab(a)
  const y = oklab(b)
  return Math.hypot(x[0] - y[0], x[1] - y[1], x[2] - y[2]) * 100
}

const seen = (a: Vec, b: Vec): number =>
  Math.min(distance(apply(PROTAN, a), apply(PROTAN, b)), distance(apply(DEUTAN, a), apply(DEUTAN, b)))

const luminance = ([r, g, b]: Vec): number => 0.2126 * r + 0.7152 * g + 0.0722 * b

const contrast = (a: Vec, b: Vec): number => {
  const [x, y] = [luminance(a), luminance(b)]
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

const palette = (theme: keyof typeof THEMES) => {
  const block = blockOf(theme)
  return {
    block,
    slots: KINDS.map((_, i) => linear(hexOf(block, `--viz-${i + 1}`))),
    surface: linear(hexOf(block, '--raised')),
    danger: linear(hexOf(block, '--danger')),
  }
}

describe.each(['light', 'dark'] as const)('step colours, %s theme', (theme) => {
  const { block, slots, surface, danger } = palette(theme)

  it('gives each kind its own slot, in step order', () => {
    KINDS.forEach((kind, i) => {
      expect(block).toContain(`--kind-${kind}: var(--viz-${i + 1});`)
    })
  })

  it('keeps colours that sit next to each other in a bar easy to tell apart', () => {
    slots.forEach((a, i) => {
      const b = slots[i + 1]
      if (!b) return
      expect(distance(a, b), `${KINDS[i]} and ${KINDS[i + 1]} in normal vision`).toBeGreaterThanOrEqual(15)
      expect(seen(a, b), `${KINDS[i]} and ${KINDS[i + 1]} with colour blindness`).toBeGreaterThanOrEqual(8)
    })
  })

  it('keeps every pair apart, even when the two are never adjacent', () => {
    slots.forEach((a, i) => {
      slots.slice(i + 1).forEach((b, k) => {
        const name = `${KINDS[i]} and ${KINDS[i + 1 + k]}`
        expect(distance(a, b), `${name} in normal vision`).toBeGreaterThanOrEqual(10)
        expect(seen(a, b), `${name} with colour blindness`).toBeGreaterThanOrEqual(6)
      })
    })
  })

  it('keeps the failure red clear of every step colour', () => {
    slots.forEach((slot, i) => {
      expect(distance(slot, danger), `${KINDS[i]} against failure`).toBeGreaterThanOrEqual(12)
      expect(seen(slot, danger), `${KINDS[i]} against failure with colour blindness`).toBeGreaterThanOrEqual(
        6,
      )
    })
  })

  it('draws every step colour at 3:1 or more against the panel', () => {
    slots.forEach((slot, i) => {
      expect(contrast(slot, surface), `${KINDS[i]} against the panel`).toBeGreaterThanOrEqual(3)
    })
  })
})

describe.each(['light', 'dark'] as const)('runs stacked by result, %s theme', (theme) => {
  const block = blockOf(theme)
  const hexOfAlias = (name: string): string => {
    const alias = new RegExp(`${name}: var\\((--[a-z0-9-]+)\\);`).exec(block)?.[1]
    return hexOf(block, alias ?? name)
  }
  const mixed = (name: string): Vec => {
    const found = new RegExp(
      `${name}: color-mix\\(in srgb, var\\((--[a-z-]+)\\) (\\d+)%, var\\((--[a-z-]+)\\)\\);`,
    ).exec(block)
    if (!found?.[1] || !found[2] || !found[3]) throw new Error(`${name} is not a mix`)
    const [over, under, part] = [hexOfAlias(found[1]), hexOfAlias(found[3]), Number(found[2]) / 100]
    const byte = (at: number): string =>
      Math.round(
        Number.parseInt(over.slice(at, at + 2), 16) * part +
          Number.parseInt(under.slice(at, at + 2), 16) * (1 - part),
      )
        .toString(16)
        .padStart(2, '0')
    return linear(`#${byte(1)}${byte(3)}${byte(5)}`)
  }
  const stack = [
    { name: 'failed', color: linear(hexOfAlias('--failure')) },
    { name: 'cancelled', color: linear(hexOfAlias('--muted')) },
    { name: 'passed', color: mixed('--chart-passed') },
    { name: 'running', color: linear(hexOfAlias('--running')) },
  ]

  it('keeps the parts that touch easy to tell apart', () => {
    stack.forEach((a, i) => {
      const b = stack[i + 1]
      if (!b) return
      const name = `${a.name} and ${b.name}`
      expect(distance(a.color, b.color), `${name} in normal vision`).toBeGreaterThanOrEqual(15)
      expect(seen(a.color, b.color), `${name} with colour blindness`).toBeGreaterThanOrEqual(6)
    })
  })

  it('keeps the failures the strongest part beside the passed runs', () => {
    const surface = linear(hexOfAlias('--raised'))
    const [failed, , passed] = stack
    expect(contrast(failed!.color, surface)).toBeGreaterThan(contrast(passed!.color, surface))
  })
})

describe.each(['light', 'dark'] as const)('interface contrast, %s theme', (theme) => {
  const block = blockOf(theme)
  const color = (name: string): Vec => {
    const alias = new RegExp(`${name}: var\\((--[a-z0-9-]+)\\);`).exec(block)?.[1]
    return linear(hexOf(block, alias ?? name))
  }

  it.each(['--canvas', '--raised', '--sunken'])('keeps text and graphics legible on %s', (surface) => {
    const background = color(surface)
    for (const name of [
      '--fg',
      '--fg-soft',
      '--muted',
      '--brand',
      '--success',
      '--failure',
      '--running',
      '--queued',
    ]) {
      expect(contrast(color(name), background), name).toBeGreaterThanOrEqual(4.5)
    }
    for (const name of ['--control-line', '--chart-cpu', '--chart-mem', '--chart-io', '--warn-fill']) {
      expect(contrast(color(name), background), name).toBeGreaterThanOrEqual(3)
    }
  })

  it('keeps the words of a tooltip legible, the quiet ones too', () => {
    const background = color('--tip-bg')
    for (const [name, own] of [
      ['--fg', '--tip-fg'],
      ['--fg-soft', '--tip-fg'],
      ['--muted', '--tip-muted'],
    ] as const) {
      expect(/\n\.tip \{[^}]*/.exec(kit)?.[0], name).toContain(`${name}: var(${own});`)
      expect(contrast(color(own), background), own).toBeGreaterThanOrEqual(4.5)
    }
  })
})

it('keeps primary action text legible at rest and on hover', () => {
  const text = linear(hexOf(tokens, '--accent-on-fill'))
  for (const fill of ['--accent-fill', '--accent-hover']) {
    expect(contrast(text, linear(hexOf(tokens, fill))), fill).toBeGreaterThanOrEqual(4.5)
  }
})
