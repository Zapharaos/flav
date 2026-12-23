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

import { map, Observable, of, switchMap, tap } from 'rxjs';

import {
  MealPlansService,
  PlanningMealPlan,
  PlanningShoppingList,
  ShoppingListsService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { QuickCreateService } from '@core/planning/quick-create.service';
import { canEdit } from '@shared/utils/permission';

/** Target the recipe is added to: a meal plan (with optional date) or a shopping list. */
export type AddTargetKind = 'plan' | 'list';

/** Option that creates the list or menu on the way. */
const NEW_TARGET = 'new';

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
      [draggable]="false"
      [dismissableMask]="true"
      [style]="{ width: '26rem' }"
      [breakpoints]="{ '640px': '94vw' }"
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
          [disabled]="!targetId()"
          [loading]="saving()"
          (onClick)="confirm()" />
      </ng-template>
    </p-dialog>
  `,
})
export class RecipeAddTargetDialogComponent {
  private readonly mealPlansApi = inject(MealPlansService);
  private readonly shoppingListsApi = inject(ShoppingListsService);
  private readonly quickCreate = inject(QuickCreateService);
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

  protected readonly targetId = signal<string | null>(null);
  protected servings = 1;
  protected date: Date | null = null;

  protected readonly title = computed(() => this.kind());

  constructor() {
    // (Re)load targets and reset the form each time the dialog opens.
    effect(() => {
      if (this.visible()) {
        untracked(() => {
          this.targetId.set(null);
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
        const options = (items ?? [])
          .filter((it) => canEdit(it.permission) || !it.permission)
          .sort((a, b) => (b.updatedAt ?? '').localeCompare(a.updatedAt ?? ''))
          .map((it) => ({ id: it.id ?? '', name: it.name ?? '' }))
          .filter((o) => o.id);
        const create = this.kind() === 'plan' ? 'mealPlans.create' : 'shoppingLists.create';
        this.options.set([...options, { id: NEW_TARGET, name: this.translate.instant(create) }]);
        // The one changed last, almost always the only one: adding takes a single tap.
        this.targetId.set(this.options()[0].id);
        this.loading.set(false);
      },
      error: (err: ApiError) => {
        this.loading.set(false);
        this.error(err);
      },
    });
  }

  protected confirm(): void {
    const targetId = this.targetId();
    if (!targetId || this.saving()) {
      return;
    }
    this.saving.set(true);
    const servings = this.servings > 0 ? this.servings : undefined;
    const add = (id: string): Observable<unknown> =>
      this.kind() === 'plan'
        ? this.mealPlansApi.addMealPlanEntry(id, {
            recipeId: this.recipeId(),
            servings,
            scheduledAt: this.date ? this.date.toISOString() : undefined,
          })
        : this.shoppingListsApi.addShoppingListItemsFromRecipe(id, this.recipeId(), servings);
    this.target(targetId).pipe(switchMap(add)).subscribe({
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

  /** The chosen list or menu, created first when it is the "new" option. */
  private target(id: string): Observable<string> {
    if (id !== NEW_TARGET) {
      return of(id);
    }
    const created$: Observable<PlanningMealPlan | PlanningShoppingList> =
      this.kind() === 'plan' ? this.quickCreate.plan() : this.quickCreate.list();
    return created$.pipe(
      map((t): TargetOption => ({ id: t.id!, name: t.name ?? '' })),
      // If adding fails, a retry must not create a second one.
      tap((t) => {
        this.options.update((o) => [t, ...o.filter((x) => x.id !== NEW_TARGET)]);
        this.targetId.set(t.id);
      }),
      map((t) => t.id),
    );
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
