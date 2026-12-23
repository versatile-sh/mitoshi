import { describe, expect, it } from 'bun:test';
import { codeBreaks, lineIndent, piecesOf } from './code-breaks';

const text = (value: string) => ({ type: 'text', value });
const element = (tagName: string, properties: object, ...children: object[]) => ({ type: 'element', tagName, properties, children });
const broken = (...children: object[]) => {
  const page = element('root', {}, ...children) as Parameters<ReturnType<typeof codeBreaks>>[0];
  codeBreaks()(page);
  return page.children!;
};

describe('piecesOf', () => {
  it('keeps a short name whole', () => {
    expect(piecesOf('--allow-remote')).toEqual(['--allow-remote']);
  });

  it('ends a line after a space, and never between the dashes of an option and its name', () => {
    expect(piecesOf('mitoshi serve --open --repo owner/name')).toEqual(['mitoshi ', 'serve ', '--open ', '--repo ', 'owner/name']);
  });

  it('divides a word that is too long after a mark or before a capital letter', () => {
    expect(piecesOf('https://github.com/acme/web/actions')).toEqual(['https://', 'github.com/', 'acme/', 'web/', 'actions']);
    expect(piecesOf('MITOSHI_WEBHOOK_SECRET')).toEqual(['MITOSHI_', 'WEBHOOK_', 'SECRET']);
    expect(piecesOf('refusesUnsignedEvents')).toEqual(['refuses', 'Unsigned', 'Events']);
  });

  it('ends a line after an opening bracket and between two places to fill in', () => {
    expect(piecesOf('github.NewSource(client)')).toEqual(['github.', 'NewSource(', 'client)']);
    expect(piecesOf('interface-<tool>-<shard>')).toEqual(['interface-', '<tool>-', '<shard>']);
    expect(piecesOf('boards.list[0].root.parts')).toEqual(['boards.', 'list[0].', 'root.', 'parts']);
  });

  it('cuts no word that has a place before it, and leaves no sign alone', () => {
    expect(piecesOf('TestWritesWithoutACookieAreUnauthenticated')).toEqual(['Test', 'Writes', 'Without', 'ACookieAre', 'Unauthenticated']);
    expect(piecesOf('mitoshi-<random>')).toEqual(['mitoshi-', '<random>']);
    expect(piecesOf('conversation_id,')).toEqual(['conversation_id,']);
  });

  it('keeps the numbers of an address together', () => {
    expect(piecesOf('http://127.0.0.1:7788')).toEqual(['http://', '127.0.0.1:7788']);
  });

  it('loses no letter and leaves no part that is too long', () => {
    for (const code of ['e6cb7813f0c1b2a3d4e5f6a7b8c9d0e1f2a3b4c5', 'curl -fsSL https://mitoshi.versatile.sh/install | sh', 'GET /api/repos/{owner}/{repo}/runs']) {
      expect(piecesOf(code).join('')).toBe(code);
      expect(Math.max(...piecesOf(code).map((piece) => piece.trimEnd().length))).toBeLessThanOrEqual(20);
    }
  });
});

describe('codeBreaks', () => {
  it('writes the places where inline code may go on in the next line', () => {
    const [code] = broken(element('code', {}, text('mitoshi serve --open')));
    expect(code!.children!.map((child) => child.value ?? child.tagName)).toEqual(['mitoshi ', 'wbr', 'serve ', 'wbr', '--open']);
  });

  it('divides nothing in a block of code', () => {
    const [block] = broken(element('pre', {}, element('code', {}, text('mitoshi serve --open'))));
    expect(block!.children![0]!.children).toHaveLength(1);
  });
});

describe('lineIndent', () => {
  const styled = (value: string) => {
    const line = element('span', { class: 'line' }, element('span', {}, text(value))) as Parameters<typeof lineIndent.line>[0];
    lineIndent.line(line);
    return line.properties!.style;
  };

  it('says how far a long line stands from the left', () => {
    expect(styled('    run: go test -json ./... | tee test.json')).toBe('--in:4');
  });

  it('leaves a short line and a line without an indentation as they are', () => {
    expect(styled('    if: always()')).toBeUndefined();
    expect(styled('mitoshi serve --repo owner/name --open --sync=background')).toBeUndefined();
  });
});
