import { piecesOf } from './code-breaks';

type Node = { type: string; tagName?: string; value?: string; properties?: Record<string, unknown>; children?: Node[] };
type Run = { size: number; space: number; divided: boolean };
type Height = { lines: number; cuts: number };

/** The letters of the text pane beside the menu, on the narrowest screen that shows both and on a wide one. */
export const panes = { narrow: 71, wide: 92 };
const gapOf = (columns: number): number => (columns > 3 ? 2 : 3);
const letter = 0.95;
const pad = 0.75;
const word = 16;
const division = 1;

/** The signs of the text font by their width, in hundredths of its size. Every other sign counts as 62. */
const signs: [width: number, those: string][] = [
  [27, 'ijlJ.,:;·'],
  [37, 'fIt()-/“”'],
  [41, 'r"'],
  [48, 'csz'],
  [57, 'aekvxyEFLSTYZ0123456789+'],
  [65, 'ABCX'],
  [79, 'wDGHNOQU&'],
  [93, 'mMW%'],
];
const widths = new Map(signs.flatMap(([width, those]) => [...those].map((sign) => [sign, width] as const)));
const size = 0.875 / 0.5 / 100;
const widthOf = (text: string): number => [...text.normalize('NFD').replace(/\p{M}/gu, '')].reduce((sum, sign) => sum + (widths.get(sign) ?? 62), 0) * size;

const childrenOf = (node: Node): Node[] => node.children ?? [];
const textOf = (node: Node): string => node.value ?? childrenOf(node).map(textOf).join('');
const cellsOf = (row: Node): Node[] => childrenOf(row).filter((node) => node.tagName === 'th' || node.tagName === 'td');
const sumOf = (numbers: number[]): number => numbers.reduce((sum, number) => sum + number, 0);

function rowsOf(node: Node): Node[] {
  return childrenOf(node).flatMap((child) => (child.tagName === 'tr' ? [child] : rowsOf(child)));
}

/** The content of one cell as the parts between two places where a line may end. */
function runsOf(cell: Node): Run[] {
  const runs: Run[] = [];
  let open = false;
  let space = 0;
  const add = (size: number, divided = false) => {
    if (open) runs.at(-1)!.size += size;
    else runs.push({ size, space, divided });
    open = true;
    space = 0;
  };
  const rest = (width: number) => {
    open = false;
    space = width;
  };
  const walk = (node: Node): void => {
    if (node.tagName === 'code') {
      add(pad);
      for (const [index, piece] of piecesOf(textOf(node)).entries()) {
        if (index) open = false;
        add(piece.trimEnd().length * letter, index > 0);
        space = piece.endsWith(' ') ? letter : 0;
      }
      add(pad);
    } else if (node.type === 'text') {
      for (const part of (node.value ?? '').split(/(\s+)/)) {
        if (/^\s/.test(part)) rest(0.5);
        else
          for (const [index, piece] of (part.match(new RegExp(`.{1,${word}}`, 'gu')) ?? []).entries()) {
            if (index) rest(0);
            add(widthOf(piece));
          }
      }
    } else for (const child of childrenOf(node)) walk(child);
  };
  walk(cell);
  return runs;
}

function heightOf(runs: Run[], width: number): Height {
  let [lines, cuts, used] = [1, 0, 0];
  for (const { size, space, divided } of runs) {
    const next = used + (used ? space : 0) + size;
    if (used && next > width) {
      lines++;
      if (divided) cuts++;
      used = size;
    } else used = next;
  }
  return { lines, cuts };
}

const lineOf = (runs: Run[]): number => sumOf(runs.map(({ size, space }, index) => size + (index ? space : 0)));

/** Finds the widths at which the rows are lowest, for one width of the whole table. A name is divided only when that saves more than a line, and what no column needs goes to the last one. */
function fitted(rows: Run[][][], floors: number[], most: number[], total: number): number[] {
  const last = floors.length - 1;
  const gap = gapOf(floors.length);
  const known = floors.map(() => new Map<number, Height[]>());
  const heights = (column: number, width: number): Height[] => {
    const found = known[column]!.get(width) ?? rows.map((row) => heightOf(row[column] ?? [], width - (column < last ? gap : 0)));
    known[column]!.set(width, found);
    return found;
  };
  const costOf = (widths: number[]): number => {
    const columns = widths.map((width, column) => heights(column, width));
    const spare = sumOf(widths.slice(0, last).map((width, column) => Math.max(0, width - most[column]!)));
    return spare / 500 + sumOf(rows.map((_, row) => Math.max(...columns.map((column) => column[row]!.lines)) + sumOf(columns.map((column) => column[row]!.cuts)) * division));
  };
  const left = Math.max(0, total - sumOf(floors));
  const wants = floors.map((floor, column) => Math.max(0, most[column]! - floor));
  const share = Math.min(1, left / Math.max(1, sumOf(wants)));
  let widths = floors.map((floor, column) => floor + Math.floor(wants[column]! * share));
  widths[last]! += Math.max(0, total - sumOf(widths));
  for (let cost = costOf(widths); ; ) {
    let best: { cost: number; widths: number[] } | undefined;
    for (const step of [1, 2, 3, 5, 8, 13])
      for (const from of floors.keys())
        for (const to of floors.keys()) {
          if (from === to || widths[from]! - step < floors[from]!) continue;
          const next = widths.map((width, column) => width + (column === to ? step : 0) - (column === from ? step : 0));
          const found = costOf(next);
          if (found < (best?.cost ?? cost) - 1e-6) best = { cost: found, widths: next };
        }
    if (!best) return widths;
    ({ cost, widths } = best);
  }
}

/** The columns of a table: the characters each one has where the pane is narrow, and its part of what a wider pane adds. */
export function columnsOf(table: Node): { least: number; grow: number }[] {
  const rows = rowsOf(table).map((row) => cellsOf(row).map(runsOf));
  const columns = Array.from({ length: Math.max(0, ...rows.map((cells) => cells.length)) }, (_, index) => rows.map((cells) => cells[index] ?? []));
  const last = columns.length - 1;
  const wide = (letters: number, index: number): number => Math.ceil(letters + (index < last ? gapOf(columns.length) : 0));
  const floors = columns.map((cells, index) => wide(Math.max(0, ...cells.flat().map((run) => run.size)), index));
  const most = columns.map((cells, index) => wide(Math.max(0, ...cells.map(lineOf)), index));
  const near = fitted(rows, floors, most, panes.narrow);
  const far = fitted(rows, near, most, panes.wide);
  const more = sumOf(far) - sumOf(near);
  return near.map((width, index) => ({ least: width, grow: more ? +((far[index]! - width) / more).toFixed(3) : index === last ? 1 : 0 }));
}

function declare(table: Node) {
  const columns = columnsOf(table);
  if (!columns.length) return;
  const names = cellsOf(rowsOf(table)[0]!).map((cell, index) => `--name-${index + 1}:"${textOf(cell).replace(/["\\;]/g, '')}"`);
  table.properties = {
    ...table.properties,
    ...(columns.length > 2 ? { dataRows: '' } : { dataPair: '' }),
    style: [`--sum:${sumOf(columns.map((column) => column.least))}`, `--gap:${gapOf(columns.length)}`, ...(columns.length > 2 ? names.slice(1) : [])].join(';'),
  };
  table.children = [
    {
      type: 'element',
      tagName: 'colgroup',
      properties: {},
      children: columns.map(({ least, grow }) => ({ type: 'element', tagName: 'col', properties: { style: `--least:${least};--grow:${grow}` }, children: [] })),
    },
    ...childrenOf(table),
  ];
}

/** Declares the width of every table column in the document, so that a font that arrives late moves no row, and the names that a phone shows beside each value. */
export function tableWidths() {
  return function walk(node: Node): void {
    for (const child of childrenOf(node)) walk(child);
    if (node.tagName === 'table') declare(node);
  };
}
