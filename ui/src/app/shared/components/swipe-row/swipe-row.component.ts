import { ChangeDetectionStrategy, Component, ElementRef, input, viewChild } from '@angular/core';

export interface SwipeAction {
  label: string;
  icon: string;
  action: () => void;
  danger?: boolean;
}

/**
 * A row with quick actions behind it: swipe left to reveal them, as on iOS. The gesture is
 * the native scroll of a scroll-snap track. Touch screens only: elsewhere the actions are
 * not rendered, so the row must offer them another way (button or menu).
 */
@Component({
  selector: 'app-swipe-row',
  host: { class: 'block min-w-0' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div #track class="flex overflow-x-auto overflow-y-hidden overscroll-x-contain snap-x snap-mandatory [scrollbar-width:none]">
      <div class="w-full shrink-0 snap-start"><ng-content /></div>
      @if (touch && actions().length) {
        <!-- The gap keeps the colour from showing at the edge of a closed row. -->
        <div class="flex shrink-0 snap-end ml-1">
          @for (a of actions(); track a.label) {
            <button
              type="button"
              class="w-20 px-1 flex flex-col items-center justify-center gap-1 text-xs font-medium text-white"
              [class]="a.danger ? 'bg-red-600' : 'bg-surface-600'"
              (click)="run(a, $event)"
              (focus)="reveal()">
              <i [class]="a.icon + ' !text-base'"></i>{{ a.label }}
            </button>
          }
        </div>
      }
    </div>
  `,
})
export class SwipeRowComponent {
  readonly actions = input<SwipeAction[]>([]);

  protected readonly touch = matchMedia('(pointer: coarse)').matches;
  private readonly track = viewChild.required<ElementRef<HTMLElement>>('track');

  protected run(a: SwipeAction, e: Event): void {
    e.stopPropagation();
    this.track().nativeElement.scrollTo({ left: 0, behavior: 'smooth' });
    a.action();
  }

  /** Reached with a keyboard or a screen reader. */
  protected reveal(): void {
    const el = this.track().nativeElement;
    el.scrollLeft = el.scrollWidth;
  }
}
