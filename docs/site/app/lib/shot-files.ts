export type Theme = 'dark' | 'light';
export type Format = 'avif' | 'webp';
export type ShotId =
  | 'fleet'
  | 'overview'
  | 'pipeline'
  | 'insights'
  | 'failures'
  | 'pr'
  | 'files'
  | 'workflows'
  | 'flaky'
  | 'trends'
  | 'cost'
  | 'queue'
  | 'logs'
  | 'alerting'
  | 'access';

type Crop = { x: number; y: number; width: number; height: number };

export type ShotFile = { source: string; width: number; height: number; crop?: Crop };

const screen = { width: 1440, height: 900 } as const;

/** The portal captures behind every product image: the source name in the capture folder and the crop that frames it. */
export const shotFiles: Record<ShotId, ShotFile> = {
  fleet: { source: 'home', ...screen },
  overview: { source: 'repo-overview', ...screen },
  pipeline: { source: 'run-pipeline', ...screen },
  insights: { source: 'run-insights', ...screen },
  failures: { source: 'failures', ...screen },
  trends: { source: 'repo-trends', ...screen },
  cost: { source: 'cost', ...screen },
  queue: { source: 'queue', ...screen },
  logs: { source: 'logs', ...screen },
  alerting: { source: 'alerting-rules', ...screen },
  pr: { source: 'pr-overview', ...screen },
  files: { source: 'pr-files', ...screen },
  workflows: { source: 'repo-workflows', ...screen },
  flaky: { source: 'flaky', ...screen },
  access: { source: 'access', ...screen },
};

const steps = [0.5, 0.75, 1] as const;

/** The pixel widths encoded for one image: half, three quarters and the full capture. */
export const shotWidths = (id: ShotId): number[] => steps.map((step) => Math.round(shotFiles[id].width * step));

/** The widths that also ship as WebP, the fallback for browsers without AVIF. */
export const webpWidths = (id: ShotId): number[] => shotWidths(id).slice(0, 2);

export const shotPath = (id: ShotId, theme: Theme, width: number, format: Format): string => `/shots/${id}-${theme}-${width}.${format}`;

/** The srcset of one image in one theme and format. */
export function shotSrcSet(id: ShotId, theme: Theme, format: Format): string {
  const widths = format === 'avif' ? shotWidths(id) : webpWidths(id);
  return widths.map((width) => `${shotPath(id, theme, width, format)} ${width}w`).join(', ');
}
