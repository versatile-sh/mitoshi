import { clay } from '@/kit/clay-pieces';

/** The clay object of each part of the docs, the closest address first. */
export const clayByPlace: [start: string, piece: keyof typeof clay][] = [
  ['/docs/start/what-is-mitoshi', 'binocularsTiny'],
  ['/docs/start/quick-start', 'flagTiny'],
  ['/docs/start/local-runs', 'toolboxVioletTiny'],
  ['/docs/start/sampler', 'gaugeTiny'],
  ['/docs/start/troubleshooting', 'wrenchVioletTiny'],
  ['/docs/start/faq', 'signpostVioletTiny'],
  ['/docs/guides/data-sources', 'plugVioletTiny'],
  ['/docs/guides/detectors-and-diagnosis', 'magnifierTiny'],
  ['/docs/guides/ci-cost', 'coinsTiny'],
  ['/docs/guides/end-to-end-tests', 'clipboardTiny'],
  ['/docs/guides/alerting', 'envelopeVioletTiny'],
  ['/docs/security/auth-and-access', 'keyVioletTiny'],
  ['/docs/security/sign-in-providers-and-bindings', 'keyVioletTiny'],
  ['/docs/security', 'padlockVioletTiny'],
  ['/docs/guides', 'bookVioletTiny'],
  ['/docs/agents', 'chainTiny'],
  ['/docs/concepts', 'pegboardTiny'],
  ['/docs/config', 'gearsTiny'],
  ['/docs/deploy', 'sproutTiny'],
  ['/docs/reference', 'bookTiny'],
  ['/docs/releases', 'stampVioletTiny'],
  ['/docs', 'signpostVioletTiny'],
];

/** The clay object that opens a page of the docs. */
export function clayOf(path: string) {
  const piece = clayByPlace.find(([start]) => path.startsWith(start))?.[1];
  return piece && clay[piece];
}
