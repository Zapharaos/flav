import { inject, Injectable } from '@angular/core';
import { catchError, map, Observable, of, shareReplay, throwError } from 'rxjs';

import { ApiError, AuthService } from '@core/auth';

/** Image sizes to ask for, in pixels: small avatars and rows, then cards and covers. */
export const IMAGE_SMALL = 96;
export const IMAGE_MEDIUM = 640;

const MAX_ENTRIES = 300;
/** After this delay an image is asked again (the server answers 304 when it is the same). */
const MAX_AGE_MS = 10 * 60 * 1000;

interface Entry {
  url$: Observable<string | null>;
  url: string | null;
  at: number;
}

/**
 * Shares downloaded images between components: the same avatar or cover shown several
 * times, or again after a navigation, is fetched once and appears without a flash.
 */
@Injectable({ providedIn: 'root' })
export class ImageCache {
  private readonly entries = new Map<string, Entry>();

  constructor() {
    inject(AuthService).sessionEnded$.subscribe(() => this.drop(''));
  }

  /** Object URL of the image, or null when it does not exist. */
  get(key: string, load: () => Observable<Blob>): Observable<string | null> {
    const cached = this.entries.get(key);
    if (cached && Date.now() - cached.at < MAX_AGE_MS) {
      return cached.url$;
    }
    this.drop(key);
    const entry: Entry = { url$: of(null), url: null, at: Date.now() };
    entry.url$ = load().pipe(
      map((blob) => (entry.url = URL.createObjectURL(blob))),
      catchError((err: ApiError) => {
        if (err.status === 404) {
          return of(null);
        }
        this.entries.delete(key);
        return throwError(() => err);
      }),
      shareReplay(1),
    );
    this.entries.set(key, entry);
    if (this.entries.size > MAX_ENTRIES) {
      this.drop(this.entries.keys().next().value!);
    }
    return entry.url$;
  }

  /** Forget every image whose key starts with the prefix (images already displayed stay). */
  drop(prefix: string): void {
    for (const [key, entry] of this.entries) {
      if (key.startsWith(prefix)) {
        this.entries.delete(key);
        if (entry.url) {
          URL.revokeObjectURL(entry.url);
        }
      }
    }
  }
}
