import { ChangeDetectionStrategy, Component, inject, input, OnInit, output } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

import { FamiliesStore } from '@core/family';
import { FamilyAvatarComponent } from '@shared/components/family-avatar/family-avatar.component';

/**
 * Picks the family groups an entity is shared with (`familyIds`). An empty
 * selection means private — no group can see it.
 *
 * One toggle chip per group, always visible: people have one to three families, and
 * this control mostly sits in dialogs, where a dropdown would open a second layer.
 *
 * Note the create/update asymmetry the API imposes: omitting `familyIds` on
 * create defaults to *every* group, while omitting it on update leaves the
 * existing grants untouched. This control always reports a concrete array, so
 * callers must decide explicitly when to omit the field rather than send `[]`,
 * which would silently make the entity private.
 *
 * Stateless — the parent owns the value.
 */
@Component({
  selector: 'app-family-shares-select',
  imports: [TranslatePipe, FamilyAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div role="group" [attr.aria-label]="'family.shares.label' | translate" class="flex flex-wrap items-center gap-2">
      @for (f of families(); track f.id) {
        <button
          type="button"
          (click)="toggle(f.id!)"
          [disabled]="disabled()"
          [attr.aria-pressed]="value().includes(f.id!)"
          class="touch-target inline-flex items-center gap-2 max-w-full min-w-0 h-9 pl-1.5 pr-3 rounded-full border text-sm transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-400"
          [class]="
            value().includes(f.id!)
              ? 'border-primary-500 bg-primary-500/10 text-surface-900 dark:text-surface-0'
              : 'border-surface-300 dark:border-surface-700 text-surface-500 dark:text-surface-400 hover:bg-surface-100 dark:hover:bg-surface-800'
          ">
          <app-family-avatar [groupId]="f.id" [name]="f.name ?? ''" [hasAvatar]="!!f.avatarKey" sizeClass="w-6 h-6 text-[10px]" />
          <span class="truncate">{{ f.name }}</span>
          <i class="pi !text-xs shrink-0" [class]="value().includes(f.id!) ? 'pi-check' : 'pi-plus'" aria-hidden="true"></i>
        </button>
      }
      @if (showPrivate() && !value().length) {
        <span class="inline-flex items-center gap-1.5 text-xs text-surface-500">
          <i class="pi pi-lock !text-xs" aria-hidden="true"></i>{{ 'family.shares.private' | translate }}
        </span>
      }
    </div>
  `,
})
export class FamilySharesSelectComponent implements OnInit {
  private readonly store = inject(FamiliesStore);

  /** Selected group ids. Empty array = private. */
  readonly value = input<string[]>([]);
  readonly valueChange = output<string[]>();
  readonly disabled = input(false);
  /** Off where people are listed too: no family does not mean private there. */
  readonly showPrivate = input(true);

  protected readonly families = this.store.families;

  ngOnInit(): void {
    this.store.ensureLoaded();
  }

  /** Ids of groups the owner has left stay in the value: their grants are kept. */
  protected toggle(id: string): void {
    const ids = this.value();
    this.valueChange.emit(ids.includes(id) ? ids.filter((other) => other !== id) : [...ids, id]);
  }
}
