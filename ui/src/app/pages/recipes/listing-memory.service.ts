import { inject, Injectable } from '@angular/core';
import { NavigationStart, Router } from '@angular/router';

import { AuthService } from '@core/auth';

/** Keeps the state of each recipe listing, to find it again with the browser's Back. */
@Injectable({ providedIn: 'root' })
export class ListingMemory {
  private readonly states = new Map<string, unknown>();
  private goingBack = false;

  constructor() {
    inject(AuthService).sessionEnded$.subscribe(() => this.states.clear());
    inject(Router).events.subscribe((e) => {
      if (e instanceof NavigationStart) {
        this.goingBack = e.navigationTrigger === 'popstate';
      }
    });
  }

  save(url: string, state: unknown): void {
    this.states.set(url, state);
  }

  /** The saved state, only when the page was reached with Back or Forward. */
  restore<T>(url: string): T | undefined {
    return this.goingBack ? (this.states.get(url) as T | undefined) : undefined;
  }
}
