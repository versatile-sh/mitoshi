import { useSyncExternalStore } from 'react';
import * as docMarks from '@/components/doc-marks';
import * as marks from '@/components/marks';
import type { Icon } from '@/components/icons';

/** Every glyph a docs page or folder can name as its icon. */
export const glyphs: Record<string, Icon | undefined> = { ...marks, ...docMarks };

/** A named glyph drawn from the page's sprite, so the server HTML carries a reference instead of the path. */
export function SpriteGlyph({ name }: { name: string }) {
  return (
    <svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true" focusable="false" className="icon">
      <use href={`#glyph-${name}`} />
    </svg>
  );
}

const subscribe = () => () => {};

/** The symbols every SpriteGlyph points at, added after hydration so they never weigh on the first paint. */
export function GlyphSprite() {
  const hydrated = useSyncExternalStore(subscribe, () => true, () => false);
  if (!hydrated) return null;
  return (
    <svg aria-hidden="true" focusable="false" width="0" height="0" style={{ position: 'absolute' }}>
      {Object.entries(glyphs).map(([name, glyph]) =>
        glyph ? (
          <symbol key={name} id={`glyph-${name}`} viewBox="0 0 256 256">
            <path d={glyph.path} />
          </symbol>
        ) : null,
      )}
    </svg>
  );
}
