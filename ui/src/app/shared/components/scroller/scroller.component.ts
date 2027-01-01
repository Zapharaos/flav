import { afterNextRender, ChangeDetectionStrategy, Component, DestroyRef, ElementRef, inject, signal, viewChild } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

/**
 * A line that scrolls sideways without a scrollbar. With a mouse, a round button appears at
 * each end that has more to show; on a touch screen, one swipes. The content is laid out in a
 * row: its items must not shrink.
 */
@Component({
  selector: 'app-scroller',
  imports: [TranslatePipe],
  host: { class: 'relative block min-w-0' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div #track (scroll)="update()" class="overflow-x-auto overscroll-x-contain [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      <div #content class="flex w-max"><ng-content /></div>
    </div>
    <!-- Out of the tab order: focusing an item already scrolls to it. -->
    @if (before()) {
      <button type="button" tabindex="-1" (click)="move(-1)" [attr.aria-label]="'common.scrollBack' | translate" [class]="button + ' left-1'">
        <i class="pi pi-chevron-left !text-xs"></i>
      </button>
    }
    @if (after()) {
      <button type="button" tabindex="-1" (click)="move(1)" [attr.aria-label]="'common.scrollForward' | translate" [class]="button + ' right-1'">
        <i class="pi pi-chevron-right !text-xs"></i>
      </button>
    }
  `,
})
export class ScrollerComponent {
  private readonly track = viewChild.required<ElementRef<HTMLElement>>('track');
  private readonly content = viewChild.required<ElementRef<HTMLElement>>('content');

  protected readonly before = signal(false);
  protected readonly after = signal(false);
  protected readonly button =
    '[@media(pointer:coarse)]:hidden absolute top-1/2 -translate-y-1/2 z-10 w-8 h-8 rounded-full flex items-center justify-center cursor-pointer shadow-md border border-surface-200 dark:border-surface-700 bg-surface-0 dark:bg-surface-800 text-surface-700 dark:text-surface-200 hover:text-primary-600 dark:hover:text-primary-400';

  constructor() {
    const destroyRef = inject(DestroyRef);
    afterNextRender(() => {
      const observer = new ResizeObserver(() => this.update());
      observer.observe(this.track().nativeElement);
      observer.observe(this.content().nativeElement);
      destroyRef.onDestroy(() => observer.disconnect());
    });
  }

  protected update(): void {
    const el = this.track().nativeElement;
    // One pixel of tolerance: the position is fractional on a zoomed page.
    this.before.set(el.scrollLeft > 1);
    this.after.set(el.scrollLeft + el.clientWidth < el.scrollWidth - 1);
  }

  /** Almost a full width, so the last item seen stays in sight. */
  protected move(direction: 1 | -1): void {
    const el = this.track().nativeElement;
    const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
    el.scrollBy({ left: direction * el.clientWidth * 0.8, behavior: still ? 'auto' : 'smooth' });
  }
}
