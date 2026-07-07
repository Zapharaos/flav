import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { InputNumber } from 'primeng/inputnumber';
import { Checkbox } from 'primeng/checkbox';
import { ProgressSpinner } from 'primeng/progressspinner';

import {
  IngredientsService,
  MealPlansService,
  PlanningMealPlan,
  PlanningShoppingListDetail,
  PlanningShoppingListItem,
  PlanningShoppingListShare,
  RecipesRecipeWithRelations,
  ShoppingListsService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { apiErrorMessage } from '@core/i18n/error-message';
import { ComboboxComponent } from '@shared/components/combobox/combobox.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';
import {
  ShareEntry,
  SharePanelComponent,
  ShareRequest,
} from '@shared/components/share-panel/share-panel.component';
import { canEdit, isOwner } from '@shared/utils/permission';
import { RecipeCoverComponent } from '../recipes/recipe-cover.component';

@Component({
  selector: 'app-shopping-list-detail',
  imports: [
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    InputNumber,
    Checkbox,
    ProgressSpinner,
    OwnerBadgeComponent,
    SharePanelComponent,
    ComboboxComponent,
    LibraryThumbComponent,
    RecipeCoverComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shopping-list-detail.component.html',
})
export class ShoppingListDetailComponent implements OnInit {
  private readonly api = inject(ShoppingListsService);
  private readonly mealPlansApi = inject(MealPlansService);
  private readonly ingredientsApi = inject(IngredientsService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly id = input.required<string>();

  protected readonly list = signal<PlanningShoppingListDetail | null>(null);
  protected readonly loading = signal(false);
  protected readonly myRecipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly myMealPlans = signal<PlanningMealPlan[]>([]);
  protected readonly recipePickerOpen = signal(false);
  protected readonly mealPlanPickerOpen = signal(false);
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<PlanningShoppingListShare[]>([]);
  protected newName = '';
  protected newQty: number | null = null;
  protected newUnit = '';

  /** Shared-library ingredient names for the add combobox suggestions. */
  protected readonly ingredientNames = signal<string[]>([]);
  /** lower(name) → library id, to show a catalog thumbnail for known ingredients. */
  private readonly ingredientIdMap = signal<Map<string, string>>(new Map());

  /** Bound to the combobox thumbnail resolver input (stable reference). */
  protected readonly ingredientIdResolver = (name: string): string | undefined =>
    this.ingredientIdByName(name);

  protected readonly owner = computed(() => isOwner(this.list()?.permission));
  protected readonly editable = computed(() => canEdit(this.list()?.permission));
  protected readonly items = computed(() =>
    [...(this.list()?.items ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );
  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
    })),
  );

  ngOnInit(): void {
    this.load();
    this.ingredientsApi.listIngredients(undefined, 200).subscribe((list) => {
      this.ingredientNames.set(list.map((i) => i.name ?? '').filter(Boolean));
      const map = new Map<string, string>();
      for (const entry of list) {
        if (entry.id && entry.name) {
          map.set(entry.name.trim().toLowerCase(), entry.id);
        }
      }
      this.ingredientIdMap.set(map);
    });
  }

  protected ingredientIdByName(name: string | null | undefined): string | undefined {
    return name ? this.ingredientIdMap().get(name.trim().toLowerCase()) : undefined;
  }

  protected toggle(it: PlanningShoppingListItem): void {
    if (!it.id || !this.editable()) {
      return;
    }
    // Optimistic flip, reconciled with the server's refreshed detail.
    const detail = this.list();
    if (detail) {
      this.list.set({
        ...detail,
        items: (detail.items ?? []).map((x) => (x.id === it.id ? { ...x, checked: !x.checked } : x)),
      });
    }
    this.api.updateShoppingListItem(this.id(), it.id, { checked: !it.checked }).subscribe({
      next: (d) => this.list.set(d),
      error: (err: ApiError) => {
        this.error(err);
        this.load();
      },
    });
  }

  protected addItem(): void {
    const name = this.newName.trim();
    if (!name) {
      return;
    }
    this.api
      .addShoppingListItem(this.id(), {
        name,
        quantity: this.newQty ?? undefined,
        unit: this.newUnit || undefined,
        position: this.items().length,
      })
      .subscribe({
        next: (d) => {
          this.list.set(d);
          this.newName = '';
          this.newQty = null;
          this.newUnit = '';
        },
        error: (err: ApiError) => this.error(err),
      });
  }

  protected removeItem(it: PlanningShoppingListItem): void {
    if (!it.id) {
      return;
    }
    this.api.removeShoppingListItem(this.id(), it.id).subscribe({
      next: (d) => this.list.set(d),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openRecipePicker(): void {
    this.recipePickerOpen.set(true);
    this.facade.list({ limit: 200, sortBy: 'title', sortDir: 'asc' }).subscribe((res) =>
      this.myRecipes.set(res.items ?? []),
    );
  }

  protected generateFromRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    this.api.addShoppingListItemsFromRecipe(this.id(), r.id).subscribe({
      next: (d) => {
        if (d.list) {
          this.list.set(d.list);
        }
        this.recipePickerOpen.set(false);
        this.toast('shoppingLists.generated');
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openMealPlanPicker(): void {
    this.mealPlanPickerOpen.set(true);
    this.mealPlansApi.listMealPlans().subscribe((p) => this.myMealPlans.set(p));
  }

  protected generateFromMealPlan(p: PlanningMealPlan): void {
    if (!p.id) {
      return;
    }
    this.api.addShoppingListItemsFromMealPlan(this.id(), p.id).subscribe({
      next: (d) => {
        if (d.list) {
          this.list.set(d.list);
        }
        this.mealPlanPickerOpen.set(false);
        this.toast('shoppingLists.generated');
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openShare(): void {
    this.shareOpen.set(true);
    this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
  }

  protected doShare(req: ShareRequest): void {
    this.sharing.set(true);
    this.api.shareShoppingList(this.id(), { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        this.toast('share.shared');
        this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => {
        this.sharing.set(false);
        this.error(err);
      },
    });
  }

  protected doUnshare(userId: string): void {
    this.api.unshareShoppingList(this.id(), userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('shoppingLists.deleteConfirmHeader'),
      message: this.translate.instant('shoppingLists.deleteConfirm'),
      icon: 'pi pi-exclamation-triangle',
      acceptButtonStyleClass: 'p-button-danger',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteShoppingList(this.id()).subscribe({
          next: () => {
            this.toast('shoppingLists.deleted');
            void this.router.navigate(['/app/shopping-lists']);
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  private load(): void {
    this.loading.set(true);
    this.api.getShoppingList(this.id()).subscribe({
      next: (l) => {
        this.list.set(l);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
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
