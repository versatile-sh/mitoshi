import { useCallback } from 'react';

/** A ref callback that calls onSeen once, when the element is at least threshold visible. Pass a stable callback. */
export function useOnceInView<T extends Element>(onSeen: () => void, threshold = 0.3) {
  return useCallback(
    (element: T | null) => {
      if (!element || typeof IntersectionObserver === 'undefined') return;
      const observer = new IntersectionObserver(
        (entries) => {
          if (!entries.some((entry) => entry.isIntersecting)) return;
          observer.disconnect();
          onSeen();
        },
        { threshold },
      );
      observer.observe(element);
      return () => observer.disconnect();
    },
    [onSeen, threshold],
  );
}
