type Node = { type: string; tagName?: string; value?: string; properties?: Record<string, unknown>; children?: Node[] };
type Need = { least: number; most: number };

const pane = 92;
const comfort = 18;
const gap = 3;

const childrenOf = (node: Node): Node[] => node.children ?? [];
const textOf = (node: Node): string => node.value ?? childrenOf(node).map(textOf).join('');
const cellsOf = (row: Node): Node[] => childrenOf(row).filter((node) => node.tagName === 'th' || node.tagName === 'td');

function rowsOf(node: Node): Node[] {
  return childrenOf(node).flatMap((child) => (child.tagName === 'tr' ? [child] : rowsOf(child)));
}

/** What the content of one cell needs in characters: its longest part that cannot break, and all of it on one line. */
function needOf(node: Node): Need {
  if (node.tagName === 'code') {
    const size = textOf(node).length * 0.95 + 1.5;
    return { least: size, most: size };
  }
  if (node.type === 'text') {
    const words = (node.value ?? '').split(/\s+/).map((word) => word.length * 0.95);
    return { least: Math.max(...words), most: (node.value ?? '').length * 0.95 };
  }
  const parts = childrenOf(node).map(needOf);
  return { least: Math.max(0, ...parts.map((part) => part.least)), most: parts.reduce((sum, part) => sum + part.most, 0) };
}

/** The columns of a table: the characters each one always gets, and its part of what is left in the pane. */
export function columnsOf(table: Node): { least: number; grow: number }[] {
  const rows = rowsOf(table).map(cellsOf);
  const count = Math.max(0, ...rows.map((cells) => cells.length));
  const needs = Array.from({ length: count }, (_, index) => {
    const cells = rows.flatMap((row) => (row[index] ? [needOf(row[index])] : []));
    const most = Math.max(...cells.map((cell) => cell.most));
    const end = index < count - 1 ? gap : 0;
    return { least: Math.max(...cells.map((cell) => cell.least), Math.min(most, comfort)) + end, most: most + end };
  });
  const left = Math.max(pane - needs.reduce((sum, need) => sum + need.least, 0), 1);
  const wants = needs.map((need) => Math.min(need.most, pane) - need.least).map((want) => Math.max(want, 0));
  const wanted = wants.reduce((sum, want) => sum + want, 0);
  const spare = Math.max(left - wanted, 0);
  const share = wanted > left ? wanted : left;
  return needs.map(({ least }, index) => ({
    least: Math.ceil(least),
    grow: +((wants[index]! + (index === count - 1 ? spare : 0)) / share).toFixed(3),
  }));
}

function declare(table: Node) {
  const columns = columnsOf(table);
  if (!columns.length) return;
  table.properties = {
    ...table.properties,
    ...(columns.length > 3 ? { dataWide: '' } : {}),
    ...(columns.length === 2 ? { dataPair: '' } : {}),
    style: `--sum:${columns.reduce((sum, column) => sum + column.least, 0)}`,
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

/** Declares the width of every table column in the document, so that a font that arrives late moves no row. */
export function tableWidths() {
  return function walk(node: Node): void {
    for (const child of childrenOf(node)) walk(child);
    if (node.tagName === 'table') declare(node);
  };
}
