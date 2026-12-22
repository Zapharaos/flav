/**
 * Absolute URL for an in-app route, suitable for copying or handing to the OS
 * share sheet. `navigator.share` rejects relative URLs.
 */
export function absoluteUrl(path: string): string {
  return new URL(path, window.location.origin).toString();
}
