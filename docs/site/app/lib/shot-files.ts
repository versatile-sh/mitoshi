export type Theme = 'dark' | 'light';
export type Format = 'avif' | 'webp';

type Size = { width: number; height: number };
type Box = Size & { x: number; y: number };

export type ShotFile = { place: string; window: Size; part: Box; widths: number[] };

/** The five screens of the product that the landing page shows as a whole. */
export const screens = ['pipeline', 'failures', 'insights', 'tests', 'home'] as const;
export type Screen = (typeof screens)[number];

const run = '/run/versatile-sh/web-shop/50322593997/1';
const canvas = `${run}?tab=pipeline`;
const failures = `${run}?tab=failures`;
const test = '/run/versatile-sh/vtc/50322554217/0?tab=tests&tool=playwright&test=3894cdafc802da9e7090e580471f10a5';

const address: Record<Screen, string> = {
  pipeline: `${run}?tab=graph`,
  failures,
  insights: `${run}?tab=insights&open=PAR004%3A6252704d`,
  tests: test,
  home: '/',
};

const desk = { width: 1344, height: 756 };
const hand = { width: 390, height: 844 };

const whole = (place: string, window: Size): ShotFile => ({ place, window, part: { x: 0, y: 0, ...window }, widths: window === hand ? [780] : [1344, 2688] });

const wide = { width: 1904, height: 945 };

/** The pictures of the product: the address in its demo, the window it is taken in, the part that is kept and the widths written. */
export const shotFiles = {
  pipeline: whole(address.pipeline, desk),
  'pipeline-phone': whole(address.pipeline, hand),
  failures: whole(address.failures, desk),
  'failures-phone': whole(`${failures}&job=5032259399707&open=f%3A441ee6ce133b`, hand),
  insights: whole(address.insights, desk),
  'insights-phone': whole(address.insights, hand),
  tests: whole(address.tests, desk),
  'tests-phone': whole(address.tests, hand),
  home: whole(address.home, desk),
  'home-phone': whole(address.home, hand),
  canvas: { place: canvas, window: { width: 1904, height: 640 }, part: { x: 272, y: 92, width: 1632, height: 548 }, widths: [1088, 1632, 2448] },
  'canvas-phone': { place: canvas, window: hand, part: { x: 0, y: 336, width: 390, height: 508 }, widths: [780, 1170] },
  test: { place: test, window: wide, part: { x: 272, y: 268, width: 1632, height: 562 }, widths: [1088, 1632, 2448] },
  'test-phone': { place: test, window: { width: 390, height: 908 }, part: { x: 0, y: 0, width: 390, height: 908 }, widths: [780, 1170] },
} satisfies Record<string, ShotFile>;

export type ShotId = keyof typeof shotFiles;

/** The width that also ships as WebP, for browsers without AVIF and for the guides. */
export function webpWidth(id: ShotId): number {
  const widths = shotFiles[id].widths;
  return widths.at(widths.length > 1 ? -2 : -1)!;
}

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
