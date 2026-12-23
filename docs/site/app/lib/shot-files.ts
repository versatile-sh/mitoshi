export type Theme = 'dark' | 'light';
export type Format = 'avif' | 'webp';

type Size = { width: number; height: number };
type Box = Size & { x: number; y: number };

export type ShotFile = { place: string; window: Size; part: Box; widths: number[]; shows: string };

/** The five screens of the product that the landing page shows as a whole. */
export const screens = ['pipeline', 'failures', 'insights', 'tests', 'home'] as const;
export type Screen = (typeof screens)[number];

const run = '/run/versatile-sh/web-shop/50322593997/1';
const failures = `${run}?tab=failures`;
const test = '/run/versatile-sh/vtc/50322554217/0?tab=tests&tool=playwright&test=3894cdafc802da9e7090e580471f10a5';

const address: Record<Screen, string> = {
  pipeline: `${run}?tab=graph`,
  failures,
  insights: `${run}?tab=insights&open=PAR004%3A6252704d`,
  tests: test,
  home: '/',
};

const words: Record<Screen, string> = {
  pipeline: 'Browser tests',
  failures: 'Received: "Card declined"',
  insights: 'A job cannot finish faster than its longest step.',
  tests: 'Screenshot comparison',
  home: 'Pay with a saved card',
};

const desk = { width: 1344, height: 756 };
const hand = { width: 390, height: 844 };

const whole = (screen: Screen, window: Size, place = address[screen]): ShotFile => ({ place, window, part: { x: 0, y: 0, ...window }, widths: window === hand ? [780] : [1344, 2688], shows: words[screen] });

const wide = { width: 1904, height: 945 };

/** The pictures of the product: the address in its demo, the window it is taken in, the part that is kept, the widths written and the words that stand there once the picture is complete. */
export const shotFiles = {
  pipeline: whole('pipeline', desk),
  'pipeline-phone': whole('pipeline', hand),
  failures: whole('failures', desk),
  'failures-phone': whole('failures', hand, `${failures}&job=5032259399707&open=f%3A441ee6ce133b`),
  insights: whole('insights', desk),
  'insights-phone': whole('insights', hand),
  tests: whole('tests', desk),
  'tests-phone': whole('tests', hand),
  home: whole('home', desk),
  'home-phone': whole('home', hand),
  timeline: { place: address.pipeline, window: { width: 880, height: 640 }, part: { x: 72, y: 92, width: 808, height: 548 }, widths: [808, 1212, 1616], shows: words.pipeline },
  'timeline-phone': { place: address.pipeline, window: hand, part: { x: 0, y: 330, width: 390, height: 514 }, widths: [780, 1170], shows: words.pipeline },
  test: { place: test, window: wide, part: { x: 272, y: 268, width: 1632, height: 562 }, widths: [1088, 1632, 2448], shows: words.tests },
  'test-phone': { place: test, window: { width: 390, height: 908 }, part: { x: 0, y: 0, width: 390, height: 908 }, widths: [780, 1170], shows: words.tests },
} satisfies Record<string, ShotFile>;

export type ShotId = keyof typeof shotFiles;

/** The width that also ships as WebP, for browsers without AVIF and for the guides. */
export function webpWidth(id: ShotId): number {
  const widths = shotFiles[id].widths;
  return widths.at(widths.length > 1 ? -2 : -1)!;
}

export const shotPath = (id: ShotId, theme: Theme, width: number, format: Format): string => `/shots/${id}-${theme}-${width}.${format}`;

/** The pictures that stand in a guide, taken at the width of its text pane. */
const guideShots = ['timeline'] as const satisfies readonly ShotId[];

/** The picture of the product that an address of a guide names, before and after the build gave the file a hash. */
export const guideShot = (src: string): (typeof guideShots)[number] | undefined => guideShots.find((id) => new RegExp(`/${id}-dark-\\d+[-.]`).test(src));

/** The srcset of one picture in one theme and format. */
export function shotSrcSet(id: ShotId, theme: Theme, format: Format): string {
  const widths = format === 'avif' ? shotFiles[id].widths : [webpWidth(id)];
  return widths.map((width) => `${shotPath(id, theme, width, format)} ${width}w`).join(', ');
}
