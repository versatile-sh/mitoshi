const FRACTION = 2 ** 32

const fractionOf = (n: number): number => ((n - Math.floor(n)) * FRACTION) | 0

const isPrime = (n: number): boolean => {
  for (let by = 2; by * by <= n; by++) if (n % by === 0) return false
  return true
}

const primes = (count: number): number[] => {
  const found: number[] = []
  for (let n = 2; found.length < count; n++) if (isPrime(n)) found.push(n)
  return found
}

const PRIMES = primes(64)
const START = PRIMES.slice(0, 8).map((p) => fractionOf(Math.sqrt(p)))
const ROUND = PRIMES.map((p) => fractionOf(Math.cbrt(p)))

const BLOCK = 64
const LENGTH = 8

const turn = (x: number, by: number): number => (x >>> by) | (x << (32 - by))

const blocksOf = (text: string): DataView => {
  const bytes = new TextEncoder().encode(text)
  const size = Math.ceil((bytes.length + 1 + LENGTH) / BLOCK) * BLOCK
  const all = new Uint8Array(size)
  all.set(bytes)
  all[bytes.length] = 0x80
  const view = new DataView(all.buffer)
  view.setUint32(size - 4, bytes.length * 8)
  return view
}

const wordsOf = (view: DataView, at: number): Int32Array => {
  const w = new Int32Array(BLOCK)
  for (let i = 0; i < BLOCK; i++) {
    if (i < 16) {
      w[i] = view.getInt32(at + i * 4)
      continue
    }
    const [a, b] = [w[i - 15] ?? 0, w[i - 2] ?? 0]
    const low = turn(a, 7) ^ turn(a, 18) ^ (a >>> 3)
    const high = turn(b, 17) ^ turn(b, 19) ^ (b >>> 10)
    w[i] = (w[i - 16] ?? 0) + low + (w[i - 7] ?? 0) + high
  }
  return w
}

const mix = (state: Int32Array, words: Int32Array): void => {
  let [a = 0, b = 0, c = 0, d = 0, e = 0, f = 0, g = 0, h = 0] = state
  for (let i = 0; i < BLOCK; i++) {
    const one = turn(e, 6) ^ turn(e, 11) ^ turn(e, 25)
    const first = (h + one + ((e & f) ^ (~e & g)) + (ROUND[i] ?? 0) + (words[i] ?? 0)) | 0
    const two = turn(a, 2) ^ turn(a, 13) ^ turn(a, 22)
    const second = (two + ((a & b) ^ (a & c) ^ (b & c))) | 0
    ;[h, g, f, e, d, c, b, a] = [g, f, e, (d + first) | 0, c, b, a, (first + second) | 0]
  }
  for (const [i, v] of [a, b, c, d, e, f, g, h].entries()) state[i] = (state[i] ?? 0) + v
}

/** The SHA-256 of a text as hexadecimal digits, which GitHub names the changes of a file by.
 * It answers at once and also on a server without TLS, where the browser has no digest of its own. */
export const sha256 = (text: string): string => {
  const state = Int32Array.from(START)
  const view = blocksOf(text)
  for (let at = 0; at < view.byteLength; at += BLOCK) mix(state, wordsOf(view, at))
  return [...state].map((word) => (word >>> 0).toString(16).padStart(8, '0')).join('')
}
