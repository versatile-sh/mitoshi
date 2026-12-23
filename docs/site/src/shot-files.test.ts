import { describe, expect, test } from 'bun:test';
import { guideShot } from '../app/lib/shot-files';

describe('guideShot', () => {
  test('names the picture of a file as the guide writes it', () => {
    expect(guideShot('/shots/timeline-dark-1242.webp')).toBe('timeline');
  });

  test('names the picture of a file as the build writes it', () => {
    expect(guideShot('/assets/timeline-dark-1242-C-Rc1wSQ.webp')).toBe('timeline');
  });

  test('leaves any other picture alone', () => {
    expect(guideShot('/assets/overview-dark-1632.webp')).toBeUndefined();
    expect(guideShot('/shots/timeline-phone-dark-780.webp')).toBeUndefined();
  });
});
