import { ChangeDetectionStrategy, Component, HostListener, input, signal } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

export interface CardMenuItem {
  label: string;
  icon: string;
  action: () => void;
  danger?: boolean;
  /** Draw a divider above this item. */
  separatorBefore?: boolean;
}

/**
 * Compact, self-contained hover/click actions menu for cards and table rows.
 * Replaces `p-menu` here to keep it small and to sidestep the popup overlay's
 * double-click quirk under zoneless change detection.
 *
 * The dropdown is `position: fixed`, anchored to the trigger's viewport rect, so
 * it escapes `overflow` clipping (e.g. inside a scrollable table) the same way
 * PrimeNG's `appendTo="body"` would. It closes on outside click, scroll or resize.
 */
@Component({
  selector: 'app-card-menu',
  imports: [TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="relative inline-flex" (click)="$event.stopPropagation()">
      <button
        type="button"
        (click)="toggle($event)"
        class="touch-target inline-flex items-center justify-center h-8 rounded text-surface-400 hover:bg-surface-100 dark:hover:bg-surface-800 transition-colors"
        [class]="label() ? 'gap-2 px-3 text-sm font-medium' : 'w-8'"
        [title]="label() || ('common.actions' | translate)"
        [attr.aria-label]="label() || ('common.actions' | translate)"
        [attr.aria-expanded]="open()">
        @if (label()) {
          {{ label() }}<i class="pi pi-chevron-down !text-xs"></i>
        } @else {
          <i class="pi pi-ellipsis-v text-xs"></i>
        }
      </button>
      @if (open()) {
        <div
          class="fixed z-50 min-w-[9rem] py-1 rounded-lg border border-surface-200 dark:border-surface-700 bg-surface-0 dark:bg-surface-900 shadow-lg"
          [style.top.px]="pos().top"
          [style.right.px]="pos().right">
          @for (it of items(); track it.label) {
            @if (it.separatorBefore) {
              <div class="my-1 border-t border-surface-200 dark:border-surface-800"></div>
            }
            <button
              type="button"
              (click)="run(it, $event)"
              class="flex items-center gap-2 w-full px-3 py-2 text-sm text-left text-surface-700 dark:text-surface-200 hover:bg-surface-100 dark:hover:bg-surface-800 transition-colors"
              [class.!text-red-500]="it.danger">
              <i class="pi text-xs w-3.5" [class]="it.icon"></i>{{ it.label }}
            </button>
          }
        </div>
      }
    </div>
  `,
})
export class CardMenuComponent {
  readonly items = input<CardMenuItem[]>([]);
  /** Text of the trigger; without it, the three dots. */
  readonly label = input('');
  protected readonly open = signal(false);
  /** Fixed-position anchor (viewport coords), computed from the trigger on open. */
  protected readonly pos = signal<{ top: number; right: number }>({ top: 0, right: 0 });

  protected toggle(e: Event): void {
    e.stopPropagation();
    if (!this.open()) {
      const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
      this.pos.set({ top: rect.bottom + 4, right: window.innerWidth - rect.right });
    }
    this.open.update((v) => !v);
  }

  protected run(item: CardMenuItem, e: Event): void {
    e.stopPropagation();
    this.open.set(false);
    item.action();
  }

  /** Close on any outside click; the trigger/items stop propagation so they don't self-close. */
  @HostListener('document:click')
  protected onDocumentClick(): void {
    this.close();
  }

  // Fixed positioning doesn't follow scroll/resize, so dismiss instead of drifting.
  @HostListener('window:scroll')
  @HostListener('window:resize')
  protected onViewportChange(): void {
    this.close();
  }

  private close(): void {
    if (this.open()) {
      this.open.set(false);
    }
  }
}
