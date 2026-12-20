import { createElement, isValidElement } from 'react';
import type { Root } from 'fumadocs-core/page-tree';
import { SpriteGlyph, glyphs } from '@/components/glyph-sprite';

/** A page tree node as plain JSON: each icon is the name of its glyph. */
export type SlimNode = { [key: string]: string | boolean | SlimNode | SlimNode[] | undefined };

const NESTED = new Set(['children', 'index', 'fallback']);
const DROPPED = new Set(['description', '$ref']);

const slim = (node: Record<string, unknown>): SlimNode => {
  const out: SlimNode = {};
  for (const [key, value] of Object.entries(node)) {
    if (DROPPED.has(key)) continue;
    if (key === 'icon') {
      const name = isValidElement<{ name?: unknown }>(value) && value.type === SpriteGlyph ? value.props.name : undefined;
      if (typeof name === 'string') out.icon = name;
    } else if (NESTED.has(key) && Array.isArray(value)) out[key] = value.map((child) => slim(child as Record<string, unknown>));
    else if (NESTED.has(key) && value && typeof value === 'object') out[key] = slim(value as Record<string, unknown>);
    else if (typeof value === 'string' || typeof value === 'boolean') out[key] = value;
  }
  return out;
};

const full = (node: SlimNode): Record<string, unknown> => {
  const out: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(node)) {
    if (key === 'icon' && typeof value === 'string') {
      if (glyphs[value]) out.icon = createElement(SpriteGlyph, { name: value });
    } else if (Array.isArray(value)) out[key] = value.map(full);
    else if (value && typeof value === 'object') out[key] = full(value);
    else out[key] = value;
  }
  return out;
};

/** Reduces the page tree to plain JSON for the route data: sprite glyph names instead of rendered SVG, no descriptions (the page footer gets its two neighbours from the loader). */
export const slimTree = (tree: Root): SlimNode => slim(tree as unknown as Record<string, unknown>);

/** Rebuilds the page tree the docs layout renders from its plain JSON form. */
export const fullTree = (tree: SlimNode): Root => full(tree) as unknown as Root;
