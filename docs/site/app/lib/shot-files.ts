export type Theme = 'dark' | 'light';
export type Format = 'avif' | 'webp';

type Size = { width: number; height: number };
type Box = Size & { x: number; y: number };

export type ShotFile = { hash: string; window: Size; part: Box; widths: number[] };

const run = '#/run/versatile-sh/vtc/50322554217/0';
const canvas = `${run}?tab=canvas`;
const test = `${run}?tab=tests&test=3894cdafc802da9e7090e580471f10a5`;
const desk = { width: 1904, height: 945 };
const wide = [1088, 1632, 2448];
const narrow = [780, 1170];

/** The pictures of the product: the address in its demo, the window it is taken in, the part that is kept and the widths written. */
export const shotFiles = {
  canvas: { hash: canvas, window: desk, part: { x: 272, y: 136, width: 1632, height: 809 }, widths: wide },
  'canvas-phone': { hash: canvas, window: { width: 390, height: 844 }, part: { x: 0, y: 350, width: 390, height: 494 }, widths: narrow },
  test: { hash: test, window: desk, part: { x: 272, y: 268, width: 1632, height: 562 }, widths: wide },
  'test-phone': { hash: test, window: { width: 390, height: 908 }, part: { x: 0, y: 0, width: 390, height: 908 }, widths: narrow },
} satisfies Record<string, ShotFile>;

export type ShotId = keyof typeof shotFiles;

/** The width that also ships as WebP, for browsers without AVIF and for the guides. */
export const webpWidth = (id: ShotId): number => shotFiles[id].widths.at(-2)!;

export const shotPath = (id: ShotId, theme: Theme, width: number, format: Format): string => `/shots/${id}-${theme}-${width}.${format}`;

/** The picture of the product that an address of a guide names, before and after the build gave the file a hash. */
export function guideShot(src: string): 'canvas' | 'test' | undefined {
  const id = /\/(canvas|test)-dark-\d+[-.]/.exec(src)?.[1];
  return id === 'canvas' || id === 'test' ? id : undefined;
}

/** The srcset of one picture in one theme and format. */
export function shotSrcSet(id: ShotId, theme: Theme, format: Format): string {
  const widths = format === 'avif' ? shotFiles[id].widths : [webpWidth(id)];
  return widths.map((width) => `${shotPath(id, theme, width, format)} ${width}w`).join(', ');
}
