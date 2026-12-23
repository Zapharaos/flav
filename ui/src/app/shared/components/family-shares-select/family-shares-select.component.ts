import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { PrimeTemplate } from 'primeng/api';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MultiSelect } from 'primeng/multiselect';
import { ToggleSwitch } from 'primeng/toggleswitch';

import { FamiliesStore } from '@core/family';
import { LanguageService } from '@core/i18n/language.service';
import { FamilyAvatarComponent } from '@shared/components/family-avatar/family-avatar.component';

/**
 * Picks the family groups an entity is shared with (`familyIds`). An empty
 * selection means private — no group can see it.
 *
 * With exactly one group there is nothing to *pick*, only to opt in or out, so
 * the multiselect collapses to a labelled switch reporting `[id]` or `[]`.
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
  imports: [FormsModule, TranslatePipe, MultiSelect, PrimeTemplate, ToggleSwitch, FamilyAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (soleFamily(); as f) {
      <div class="flex items-center gap-3 rounded-lg border border-surface-200 dark:border-surface-800 px-3 py-2">
        <app-family-avatar
          [groupId]="f.value"
          [name]="f.label"
          [hasAvatar]="f.hasAvatar"
          sizeClass="w-7 h-7 text-[10px]" />
        <span class="text-sm truncate flex-1 min-w-0">{{ f.label }}</span>
        <p-toggleswitch
          [ariaLabel]="f.label"
          [ngModel]="value().length > 0"
          [ngModelOptions]="{ standalone: true }"
          [disabled]="disabled()"
          (ngModelChange)="valueChange.emit($event ? [f.value!] : [])" />
      </div>
    } @else {
    <p-multiSelect
      [options]="options()"
      [ngModel]="value()"
      (ngModelChange)="valueChange.emit($event)"
      optionLabel="label"
      optionValue="value"
      [showToggleAll]="true"
      [showHeader]="false"
      [disabled]="disabled()"
      [ariaLabel]="'family.shares.label' | translate"
      [placeholder]="privateLabel()"
      [selectedItemsLabel]="selectedLabel()"
      [maxSelectedLabels]="2"
      [styleClass]="'text-sm ' + styleClass()"
      appendTo="body">
      <!-- The closed control: PrimeNG renders plain labels, so re-render with avatars.
           The template context holds the resolved option objects, not the raw values.
           PrimeNG still shows the placeholder itself when nothing is selected. -->
      <ng-template pTemplate="selectedItems" let-picked>
        @if (picked?.length) {
          <span class="flex items-center gap-1.5 flex-wrap">
            @for (o of picked.slice(0, 2); track o.value) {
              <span class="inline-flex items-center gap-1.5 min-w-0">
                <app-family-avatar
                  [groupId]="o.value"
                  [name]="o.label"
                  [hasAvatar]="o.hasAvatar"
                  sizeClass="w-5 h-5 text-[9px]" />
                <span class="truncate">{{ o.label }}</span>
              </span>
            }
            @if (picked.length > 2) {
              <span class="text-surface-500">+{{ picked.length - 2 }}</span>
            }
          </span>
        }
      </ng-template>
      <ng-template pTemplate="item" let-option>
        <span class="flex items-center gap-2 min-w-0">
          <app-family-avatar
            [groupId]="option.value"
            [name]="option.label"
            [hasAvatar]="option.hasAvatar"
            sizeClass="w-6 h-6 text-[10px]" />
          <span class="truncate">{{ option.label }}</span>
        </span>
      </ng-template>
    </p-multiSelect>
    }
  `,
})
export class FamilySharesSelectComponent implements OnInit {
  private readonly store = inject(FamiliesStore);
  private readonly translate = inject(TranslateService);
  private readonly language = inject(LanguageService);

  /** Selected group ids. Empty array = private. */
  readonly value = input<string[]>([]);
  readonly valueChange = output<string[]>();
  readonly disabled = input(false);
  readonly styleClass = input('w-full');

  ngOnInit(): void {
    this.store.ensureLoaded();
  }

  protected readonly options = computed(() =>
    this.store
      .families()
      .map((f) => ({ label: f.name ?? '', value: f.id, hasAvatar: !!f.avatarKey })),
  );

  /** The only group the user belongs to, or null — picks the switch over the multiselect. */
  protected readonly soleFamily = computed(() => {
    const opts = this.options();
    return opts.length === 1 ? opts[0] : null;
  });


  /** Shown when nothing is selected — the entity is visible to the owner only. */
  protected readonly privateLabel = computed(() => {
    this.language.current();
    return this.translate.instant('family.shares.private');
  });

  protected readonly selectedLabel = computed(() => {
    this.language.current();
    return this.translate.instant('family.shares.selected');
  });

  /** True when the user belongs to no group: the control has nothing to offer. */
  readonly hasFamilies = computed(() => this.store.families().length > 0);
}
