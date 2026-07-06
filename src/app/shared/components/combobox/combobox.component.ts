import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  input,
  model,
  signal,
  viewChild,
} from '@angular/core';
import { TranslateService } from '@ngx-translate/core';

import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';

export type ComboboxImageKind = 'ingredient' | 'utensil' | null;

/**
 * Click-and-type combobox (Notion/Linear style): type to filter existing options,
 * pick one, or create a new value by name — the backend resolves/creates by name
 * on save, so "create" just adds the typed value locally. Optional library
 * thumbnails are shown for ingredient/utensil options. Works in single mode
 * (bind `value`) or multiple mode (bind `values`, chips).
 */
@Component({
  selector: 'app-combobox',
  imports: [LibraryThumbComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="relative">
      <div
        (click)="focusInput()"
        class="flex flex-wrap items-center gap-1.5 min-h-[2.1rem] rounded-md border border-surface-300 dark:border-surface-700 bg-transparent pl-2 pr-8 py-1 cursor-text"
        [class.!border-primary-400]="open()">
        @if (multiple()) {
          @for (v of values(); track v; let i = $index) {
            <span class="inline-flex items-center gap-1 pl-1 pr-1.5 py-0.5 rounded-full text-xs bg-surface-100 dark:bg-surface-800">
              @if (imageKind()) {
                <app-library-thumb [kind]="imageKind()!" [id]="resolveId(v)" size="1.1rem" />
              }
              {{ v }}
              <button type="button" class="text-surface-400 hover:text-red-500" (mousedown)="$event.preventDefault()" (click)="removeAt(i)">
                <i class="pi pi-times text-[10px]"></i>
              </button>
            </span>
          }
        } @else if (imageKind() && value()) {
          <app-library-thumb [kind]="imageKind()!" [id]="resolveId(value())" size="1.3rem" />
        }
        <input
          #input
          class="flex-1 min-w-[6rem] bg-transparent outline-none text-sm py-0.5"
          [value]="query()"
          [placeholder]="placeholder()"
          (focus)="open.set(true)"
          (input)="onInput($any($event.target).value)"
          (keydown.enter)="onEnter($event)"
          (keydown.backspace)="onBackspace()"
          (keydown.escape)="open.set(false)"
          (blur)="onBlur()" />
        <i class="pi pi-chevron-down text-xs text-surface-400 absolute right-2.5 top-1/2 -translate-y-1/2 pointer-events-none"></i>
      </div>

      @if (open()) {
        <div class="absolute z-50 mt-1 w-full max-h-56 overflow-auto rounded-md border border-surface-200 dark:border-surface-700 bg-surface-0 dark:bg-surface-900 shadow-lg py-1">
          @if (showCreate()) {
            <button
              type="button"
              class="flex w-full items-center gap-2 px-3 py-2 text-sm font-medium text-primary-500 hover:bg-surface-100 dark:hover:bg-surface-800"
              (mousedown)="$event.preventDefault()"
              (click)="create()">
              <i class="pi pi-plus text-xs"></i>{{ createLabel() }}
            </button>
          }
          @for (opt of filtered(); track opt) {
            <button
              type="button"
              class="flex w-full items-center gap-2 px-3 py-2 text-sm text-left hover:bg-surface-100 dark:hover:bg-surface-800"
              (mousedown)="$event.preventDefault()"
              (click)="select(opt)">
              @if (imageKind()) {
                <app-library-thumb [kind]="imageKind()!" [id]="resolveId(opt)" size="1.3rem" />
              }
              <span class="truncate">{{ opt }}</span>
            </button>
          } @empty {
            @if (!showCreate()) {
              <div class="px-3 py-2 text-sm text-surface-500">{{ emptyLabel() }}</div>
            }
          }
        </div>
      }
    </div>
  `,
})
export class ComboboxComponent {
  private readonly translate = inject(TranslateService);

  readonly multiple = input(false);
  readonly options = input<string[]>([]);
  readonly placeholder = input('');
  readonly imageKind = input<ComboboxImageKind>(null);
  readonly idResolver = input<((name: string) => string | undefined) | null>(null);

  /** Single-mode value (free text). */
  readonly value = model<string>('');
  /** Multiple-mode values (chips). */
  readonly values = model<string[]>([]);

  protected readonly open = signal(false);
  protected readonly query = signal('');

  private readonly inputEl = viewChild<ElementRef<HTMLInputElement>>('input');

  constructor() {
    // In single mode the text field mirrors the current value.
    effect(() => {
      if (!this.multiple()) {
        this.query.set(this.value());
      }
    });
  }

  protected readonly filtered = computed(() => {
    const q = this.query().trim().toLowerCase();
    const chosen = new Set((this.multiple() ? this.values() : []).map((s) => s.toLowerCase()));
    return this.options()
      .filter((o) => !chosen.has(o.toLowerCase()) && (!q || o.toLowerCase().includes(q)))
      .slice(0, 50);
  });

  protected readonly showCreate = computed(() => {
    const q = this.query().trim();
    if (!q) {
      return false;
    }
    const ql = q.toLowerCase();
    const inOptions = this.options().some((o) => o.toLowerCase() === ql);
    const inValues = this.multiple() && this.values().some((v) => v.toLowerCase() === ql);
    return !inOptions && !inValues;
  });

  protected createLabel(): string {
    return this.translate.instant('combobox.create', { name: this.query().trim() });
  }
  protected emptyLabel(): string {
    return this.translate.instant('common.noResults');
  }

  protected resolveId(name: string): string | undefined {
    return this.idResolver()?.(name);
  }

  protected focusInput(): void {
    this.inputEl()?.nativeElement.focus();
    this.open.set(true);
  }

  protected onInput(text: string): void {
    this.query.set(text);
    this.open.set(true);
    if (!this.multiple()) {
      this.value.set(text);
    }
  }

  protected select(option: string): void {
    if (this.multiple()) {
      if (!this.values().some((v) => v.toLowerCase() === option.toLowerCase())) {
        this.values.set([...this.values(), option]);
      }
      this.query.set('');
    } else {
      this.value.set(option);
      this.query.set(option);
      this.open.set(false);
    }
  }

  protected create(): void {
    const name = this.query().trim();
    if (!name) {
      return;
    }
    this.select(name);
  }

  protected onEnter(event: Event): void {
    event.preventDefault();
    const q = this.query().trim();
    if (!q) {
      this.open.set(false);
      return;
    }
    if (this.multiple()) {
      this.select(q);
    } else {
      this.open.set(false);
    }
  }

  protected onBackspace(): void {
    if (this.multiple() && this.query() === '' && this.values().length) {
      this.values.set(this.values().slice(0, -1));
    }
  }

  protected removeAt(index: number): void {
    this.values.set(this.values().filter((_, i) => i !== index));
  }

  protected onBlur(): void {
    // Delay so a click on an option (which fires after blur) still registers.
    setTimeout(() => this.open.set(false), 120);
  }
}
