import { notFound as nextNotFound, redirect as nextRedirect } from 'next/navigation';

// The routing of the framework, for server components: see navigation.ts

/** Leaves the page being rendered for href */
export function redirect(href: string): never {
  nextRedirect(href);
}

/** Leaves the page being rendered for the "not found" one */
export function notFound(): never {
  nextNotFound();
}
