export type Theme = 'dark' | 'light';
export type Format = 'avif' | 'webp';

type Size = { width: number; height: number };

export type ShotFile = { place: string; window: Size; from?: string; part: Size; widths: number[]; shows: string };

/** The five screens of the product that the landing page shows as a whole. */
export const screens = ['pipeline', 'failures', 'insights', 'tests', 'home'] as const;
export type Screen = (typeof screens)[number];

const run = '/run/versatile-sh/web-shop/50322593997/1';
const failures = `${run}?tab=failures`;
const test = `${run}?tab=tests&test=72695b65294d80f8b1ed0ae66554c456`;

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

const whole = (screen: Screen, window: Size, place = address[screen]): ShotFile => ({ place, window, part: window, widths: window === hand ? [780] : [1344, 2688], shows: words[screen] });

/** The pictures of the product: the address in its demo, the window it is taken in, the part that is kept with the element whose corner it begins at, the widths written and the words that stand there once the picture is complete. */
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
  timeline: { place: address.pipeline, window: { width: 900, height: 640 }, from: '.section-tabs', part: { width: 828, height: 548 }, widths: [828, 1242, 1656], shows: words.pipeline },
  'timeline-phone': { place: address.pipeline, window: hand, from: '.tl-stage', part: { width: 390, height: 505 }, widths: [780, 1170], shows: words.pipeline },
  test: { place: test, window: { width: 2513, height: 1100 }, from: '.e2e-one', part: { width: 1344, height: 630 }, widths: [1008, 1344, 2688], shows: words.tests },
  'test-phone': { place: test, window: { width: 391, height: 844 }, from: '.e2e-attempt > .cell', part: { width: 390, height: 612 }, widths: [780, 1170], shows: words.tests },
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
