import { Directive, ElementRef, inject, input, OnDestroy, OnInit, output } from '@angular/core';

/**
 * Emits `appInfiniteScroll` whenever the host element (a sentinel placed at the
 * end of a list) scrolls into view, so the caller can load the next page. Set
 * `infiniteScrollDisabled` to true to pause (no more pages, or a load in flight).
 *
 * Usage:
 * ```html
 * <div appInfiniteScroll [infiniteScrollDisabled]="!hasMore() || loading()"
 *      (appInfiniteScroll)="loadMore()"></div>
 * ```
 */
@Directive({
  selector: '[appInfiniteScroll]',
})
export class InfiniteScrollDirective implements OnInit, OnDestroy {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  /** Pause the observer (e.g. no more pages or a request already running). */
  readonly infiniteScrollDisabled = input(false);
  /** Emitted when the sentinel becomes visible and the directive is enabled. */
  readonly appInfiniteScroll = output<void>();

  private observer?: IntersectionObserver;

  ngOnInit(): void {
    // Fire a little before the sentinel is fully visible for a seamless feel.
    this.observer = new IntersectionObserver(
      (entries) => {
        if (!this.infiniteScrollDisabled() && entries.some((e) => e.isIntersecting)) {
          this.appInfiniteScroll.emit();
        }
      },
      { rootMargin: '300px' },
    );
    this.observer.observe(this.host.nativeElement);
  }

  ngOnDestroy(): void {
    this.observer?.disconnect();
  }
}
