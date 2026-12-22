import { describe, expect, test } from 'bun:test';
import { guideShot } from '../app/lib/shot-files';

describe('guideShot', () => {
  test('names the picture of a file as the guide writes it', () => {
    expect(guideShot('/shots/canvas-dark-1632.webp')).toBe('canvas');
  });

  test('names the picture of a file as the build writes it', () => {
    expect(guideShot('/assets/test-dark-1632-C-Rc1wSQ.webp')).toBe('test');
  });

  test('leaves any other picture alone', () => {
    expect(guideShot('/assets/overview-dark-1632.webp')).toBeUndefined();
    expect(guideShot('/shots/canvas-phone-dark-780.webp')).toBeUndefined();
  });
});
