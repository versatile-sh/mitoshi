type Variant = 'primary' | 'secondary' | 'quiet';
type Size = 'md' | 'sm';

/** The class string of every text button and button-looking link: one skin, three variants, two sizes. */
export function button({ variant = 'primary', size = 'md' }: { variant?: Variant; size?: Size } = {}): string {
  return `btn btn-${variant}${size === 'sm' ? ' btn-sm' : ''}`;
}
