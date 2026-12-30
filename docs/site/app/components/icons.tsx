import type { JSX, SVGProps } from 'react';

export type IconProps = SVGProps<SVGSVGElement>;

export type Icon = ((props: IconProps) => JSX.Element) & { readonly path: string };

/** A Phosphor regular glyph as an inline, decorative SVG that takes its colour from `currentColor` and its size from the `icon` class. */
export function icon(d: string): Icon {
  const Glyph = ({ className, ...props }: IconProps) => (
    <svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true" focusable="false" className={className ? `icon ${className}` : 'icon'} {...props}>
      <path d={d} />
    </svg>
  );
  return Object.assign(Glyph, { path: d });
}

