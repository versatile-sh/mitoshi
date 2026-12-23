import { describe, expect, it } from 'bun:test';
import { brotliCompressSync, brotliDecompressSync, constants, gunzipSync } from 'node:zlib';
import { compress } from './compress';

const words = ['cache', 'runner', 'job', 'step', 'browser', 'build', 'retention', 'token', 'sampler', 'queue', 'artifact', 'workflow'];

function textOf(letters: number): Uint8Array<ArrayBuffer> {
  let [text, seed] = ['', 7];
  while (text.length < letters) {
    seed = (seed * 48271) % 2147483647;
    text += `${words[seed % words.length]} ${seed % 1000} `;
  }
  return new TextEncoder().encode(text.slice(0, letters));
}

const levelOf = (raw: Uint8Array, quality: number) => brotliCompressSync(raw, { params: { [constants.BROTLI_PARAM_QUALITY]: quality } }).length;

describe('compress', () => {
  it('gives the same text back', async () => {
    const raw = textOf(20_000);
    expect(new Uint8Array(brotliDecompressSync(await compress(raw, 'br')))).toEqual(raw);
    expect(new Uint8Array(gunzipSync(await compress(raw, 'gzip')))).toEqual(raw);
  });

  it('makes a page as small as it can be', async () => {
    const page = textOf(100_000);
    expect((await compress(page, 'br')).length).toBe(levelOf(page, 11));
  });

  it('does not take the slowest level for a text as large as the search index', async () => {
    const index = textOf(200_000);
    expect((await compress(index, 'br')).length).toBe(levelOf(index, 9));
    expect(levelOf(index, 9)).not.toBe(levelOf(index, 11));
  });

  it('lets the server answer meanwhile', async () => {
    const order: string[] = [];
    const work = compress(textOf(1_500_000), 'br').then(() => order.push('compressed'));
    setTimeout(() => order.push('answered'), 0);
    await work;
    expect(order).toEqual(['answered', 'compressed']);
  });
});
