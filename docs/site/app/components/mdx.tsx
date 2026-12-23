import defaultMdxComponents from 'fumadocs-ui/mdx';
import type { MDXComponents } from 'mdx/types';
import type { ComponentProps } from 'react';
import { guideShot } from '@/lib/shot-files';
import { Shot } from './shot';
import { StartCards } from './start-cards';

/** A picture of a guide; a picture of the product follows the theme of the page. */
function Picture(props: ComponentProps<'img'>) {
  const id = guideShot(String(props.src));
  if (id) return <Shot id={id} alt={props.alt ?? ''} sizes="50.5rem" />;
  return <img loading="lazy" decoding="async" {...props} />;
}

export function getMDXComponents(components?: MDXComponents) {
  return { ...defaultMdxComponents, img: Picture, StartCards, ...components } satisfies MDXComponents;
}

export const useMDXComponents = getMDXComponents;

declare global {
  type MDXProvidedComponents = ReturnType<typeof getMDXComponents>;
}
