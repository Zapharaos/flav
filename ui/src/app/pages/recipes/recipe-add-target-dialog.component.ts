import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  model,
  output,
  signal,
  untracked,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { DatePicker } from 'primeng/datepicker';
import { Dialog } from 'primeng/dialog';
import { InputNumber } from 'primeng/inputnumber';
import { Select } from 'primeng/select';

import { Observable } from 'rxjs';

import {
  MealPlansService,
  PlanningMealPlan,
  PlanningShoppingList,
  ShoppingListsService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { canEdit } from '@shared/utils/permission';

/** Target the recipe is added to: a meal plan (with optional date) or a shopping list. */
export type AddTargetKind = 'plan' | 'list';

interface TargetOption {
  id: string;
  name: string;
}

/**
 * Small dialog to add the current recipe to one of the user's meal plans or
 * shopping lists. For meal plans a date is optional (`scheduledAt`); for shopping
 * lists the recipe's ingredients are expanded into items scaled to the servings.
 * The dialog owns the API call and toasts on success, then emits `done`.
 */
@Component({
  selector: 'app-recipe-add-target-dialog',
  imports: [FormsModule, TranslatePipe, ButtonModule, DatePicker, Dialog, InputNumber, Select],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p-dialog
      [visible]="visible()"
      (visibleChange)="visible.set($event)"
      [modal]="true"
      [style]="{ width: '26rem' }"
      [header]="(kind() === 'plan' ? 'recipes.addToPlan' : 'recipes.addToList') | translate">
      <div class="flex flex-col gap-4 pt-1">
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium text-surface-500">
            {{ (kind() === 'plan' ? 'recipes.addDialog.plan' : 'recipes.addDialog.list') | translate }}
          </label>
          <p-select
            [options]="options()"
            [(ngModel)]="targetId"
            optionLabel="name"
            optionValue="id"
            [loading]="loading()"
            [placeholder]="'recipes.addDialog.select' | translate"
            [emptyMessage]="'recipes.addDialog.empty' | translate"
            appendTo="body"
            styleClass="w-full" />
        </div>

        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium text-surface-500">{{ 'recipes.field.servings' | translate }}</label>
          <p-inputNumber [(ngModel)]="servings" [min]="1" [showButtons]="true" styleClass="w-full" />
        </div>

        @if (kind() === 'plan') {
          <div class="flex flex-col gap-1.5">
            <label class="text-xs font-medium text-surface-500">
              {{ 'recipes.addDialog.date' | translate }}
              <span class="text-surface-400 font-normal">({{ 'common.optional' | translate }})</span>
            </label>
            <p-datepicker [(ngModel)]="date" dateFormat="dd/mm/yy" [showButtonBar]="true" appendTo="body" styleClass="w-full" />
          </div>
        }
      </div>

      <ng-template pTemplate="footer">
        <p-button severity="secondary" [text]="true" [label]="'common.cancel' | translate" (onClick)="visible.set(false)" />
        <p-button
          [label]="'common.add' | translate"
          icon="pi pi-plus"
          [disabled]="!targetId"
          [loading]="saving()"
          (onClick)="confirm()" />
      </ng-template>
    </p-dialog>
  `,
})
export class RecipeAddTargetDialogComponent {
  private readonly mealPlansApi = inject(MealPlansService);
  private readonly shoppingListsApi = inject(ShoppingListsService);
  private readonly messages = inject(MessageService);
  private readonly translate = inject(TranslateService);

  readonly visible = model(false);
  readonly kind = input<AddTargetKind>('list');
  readonly recipeId = input.required<string>();
  readonly defaultServings = input<number | undefined>(undefined);

  /** Emitted after a successful add so the parent can refresh/react if needed. */
  readonly done = output<void>();

  protected readonly options = signal<TargetOption[]>([]);
  protected readonly loading = signal(false);
  protected readonly saving = signal(false);

  protected targetId: string | null = null;
  protected servings = 1;
  protected date: Date | null = null;

  protected readonly title = computed(() => this.kind());

  constructor() {
    // (Re)load targets and reset the form each time the dialog opens.
    effect(() => {
      if (this.visible()) {
        untracked(() => {
          this.targetId = null;
          this.date = null;
          this.servings = this.defaultServings() && this.defaultServings()! > 0 ? this.defaultServings()! : 1;
          this.loadTargets();
        });
      }
    });
  }

  private loadTargets(): void {
    this.loading.set(true);
    const source$: Observable<Array<PlanningMealPlan | PlanningShoppingList>> =
      this.kind() === 'plan'
        ? this.mealPlansApi.listMealPlans(false)
        : this.shoppingListsApi.listShoppingLists(false);
    source$.subscribe({
      next: (items) => {
        this.options.set(
          (items ?? [])
            .filter((it) => canEdit(it.permission) || !it.permission)
            .map((it) => ({ id: it.id ?? '', name: it.name ?? '' }))
            .filter((o) => o.id),
        );
        this.loading.set(false);
      },
      error: (err: ApiError) => {
        this.loading.set(false);
        this.error(err);
      },
    });
  }

  protected confirm(): void {
    const targetId = this.targetId;
    if (!targetId || this.saving()) {
      return;
    }
    this.saving.set(true);
    const servings = this.servings > 0 ? this.servings : undefined;
    const req$: Observable<unknown> =
      this.kind() === 'plan'
        ? this.mealPlansApi.addMealPlanEntry(targetId, {
            recipeId: this.recipeId(),
            servings,
            scheduledAt: this.date ? this.date.toISOString() : undefined,
          })
        : this.shoppingListsApi.addShoppingListItemsFromRecipe(targetId, this.recipeId(), servings);
    req$.subscribe({
      next: () => {
        this.saving.set(false);
        this.visible.set(false);
        this.toast(this.kind() === 'plan' ? 'recipes.addedToPlan' : 'recipes.addedToList');
        this.done.emit();
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  private toast(key: string): void {
    this.messages.add({
      severity: 'success',
      summary: this.translate.instant('toast.success'),
      detail: this.translate.instant(key),
    });
  }

  private error(err: ApiError): void {
    this.messages.add({
      severity: 'error',
      summary: this.translate.instant('toast.error'),
      detail: apiErrorMessage(this.translate, err),
    });
  }
}
