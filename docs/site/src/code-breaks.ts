type Node = { type: string; tagName?: string; value?: string; properties?: Record<string, unknown>; children?: Node[] };

const whole = 15;
const most = 20;
const least = 4;
const long = 40;
const levels = [/(?<=\s)(?=\S)/, /(?<=\S[/,;=&?|])(?![/,;=&?|]|$)/, /(?<=[_.:@])(?<!\d[.:])(?![_.:@]|$)|(?<=[\p{L}\d>]-)(?=[\p{L}\d<])|(?<=\p{Ll})(?=\p{Lu})|(?<=[\p{L}\d][([{])(?=[\p{L}"'])/u];

const textOf = (node: Node): string => node.value ?? (node.children ?? []).map(textOf).join('');
const lengthOf = (part: string): number => part.trimEnd().length;

function joined(parts: string[]): string[] {
  const out: string[] = [];
  for (const part of parts) {
    if (!out.length || lengthOf(out.at(-1)!) >= least) out.push(part);
    else {
      const short = out.pop()!;
      if (out.length && lengthOf(short + part) > whole && lengthOf(out.at(-1)! + short) <= whole) out.push(out.pop()! + short, part);
      else out.push(short + part);
    }
  }
  if (out.length > 1 && lengthOf(out.at(-1)!) < least) out.splice(-2, 2, out.at(-2)! + out.at(-1)!);
  return out;
}

function cut(part: string): string[] {
  const length = lengthOf(part);
  return length > most ? part.match(new RegExp(`.{1,${Math.ceil(length / Math.ceil(length / whole))}}\\s*`, 'gsu'))! : [part];
}

/** The parts of a name, a path or a command that stay together. A short one is never divided, and an option never after its dashes. */
export function piecesOf(code: string): string[] {
  const parts = levels.reduce((found, level) => found.flatMap((part) => (lengthOf(part) > whole ? joined(part.split(level)) : [part])), [code]);
  return parts.flatMap(cut);
}

function divide(code: Node) {
  const [first, ...rest] = piecesOf(textOf(code)).map((value): Node => ({ type: 'text', value }));
  if (rest.length) code.children = [first!, ...rest.flatMap((piece): Node[] => [{ type: 'element', tagName: 'wbr', properties: {}, children: [] }, piece])];
}

/** Tells the style sheet how far a long line of a code block stands from the left, for the highlighter that writes the block. */
export const lineIndent = {
  name: 'mitoshi:line-indent',
  line(node: Node): void {
    const text = textOf(node);
    const spaces = text.search(/\S/);
    if (spaces > 0 && text.length > long) node.properties = { ...node.properties, style: `--in:${spaces}` };
  },
};

/** Says where inline code may go on in the next line. */
export function codeBreaks() {
  return function walk(node: Node): void {
    if (node.tagName === 'pre') return;
    for (const child of node.children ?? []) walk(child);
    if (node.tagName === 'code') divide(node);
  };
}
