import { promisify } from 'node:util';
import { brotliCompress, constants, gzip } from 'node:zlib';

export type Encoding = 'br' | 'gzip';

const brotli = promisify(brotliCompress);
const zip = promisify(gzip);
const page = 128 * 1024;

/** Compresses a text without holding the server. A page becomes as small as it can; a larger text, such as the search index, takes a level that is done in a second instead of twenty. */
export async function compress(raw: Uint8Array, encoding: Encoding): Promise<Uint8Array<ArrayBuffer>> {
  if (encoding === 'gzip') return new Uint8Array(await zip(raw, { level: 9 }));
  return new Uint8Array(await brotli(raw, { params: { [constants.BROTLI_PARAM_QUALITY]: raw.length > page ? 9 : constants.BROTLI_MAX_QUALITY } }));
}
