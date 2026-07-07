import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Observable } from 'rxjs';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Select } from 'primeng/select';
import { ProgressSpinner } from 'primeng/progressspinner';

import {
  MealPlansService,
  PlanningMealPlanDetail,
  PlanningMealPlanEntry,
  PlanningMealPlanEntryInput,
  PlanningMealPlanShare,
  RecipesRecipeWithRelations,
  ShoppingListsService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { apiErrorMessage } from '@core/i18n/error-message';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';
import {
  ShareEntry,
  SharePanelComponent,
  ShareRequest,
} from '@shared/components/share-panel/share-panel.component';
import { canEdit, isOwner } from '@shared/utils/permission';
import { RecipeCoverComponent } from '../recipes/recipe-cover.component';

@Component({
  selector: 'app-meal-plan-detail',
  imports: [
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Select,
    ProgressSpinner,
    OwnerBadgeComponent,
    SharePanelComponent,
    RecipeCoverComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './meal-plan-detail.component.html',
})
export class MealPlanDetailComponent implements OnInit {
  private readonly api = inject(MealPlansService);
  private readonly shoppingListsApi = inject(ShoppingListsService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly id = input.required<string>();

  protected readonly plan = signal<PlanningMealPlanDetail | null>(null);
  protected readonly loading = signal(false);
  protected readonly myRecipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<PlanningMealPlanShare[]>([]);
  protected readonly createListOpen = signal(false);
  protected readonly creatingList = signal(false);
  protected selectedRecipeId: string | null = null;
  protected freeText = '';
  protected newListName = '';

  protected readonly owner = computed(() => isOwner(this.plan()?.permission));
  protected readonly editable = computed(() => canEdit(this.plan()?.permission));
  protected readonly entries = computed(() =>
    [...(this.plan()?.entries ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );
  /** recipeId → full recipe, so entries (which only carry id/title) can show a cover. */
  protected readonly recipesById = computed(
    () => new Map(this.myRecipes().map((r) => [r.id, r])),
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
    this.facade.list({ limit: 200, sortBy: 'title', sortDir: 'asc' }).subscribe((res) =>
      this.myRecipes.set(res.items ?? []),
    );
  }

  protected recipeFor(id?: string): RecipesRecipeWithRelations | null {
    return id ? this.recipesById().get(id) ?? null : null;
  }

  protected addRecipeEntry(): void {
    if (!this.selectedRecipeId) {
      return;
    }
    this.mutate(
      this.api.addMealPlanEntry(this.id(), {
        recipeId: this.selectedRecipeId,
        position: this.entries().length,
      }),
    );
    this.selectedRecipeId = null;
  }

  protected addTextEntry(): void {
    const label = this.freeText.trim();
    if (!label) {
      return;
    }
    this.mutate(this.api.addMealPlanEntry(this.id(), { label, position: this.entries().length }));
    this.freeText = '';
  }

  protected removeEntry(e: PlanningMealPlanEntry): void {
    if (e.id) {
      this.mutate(this.api.removeMealPlanEntry(this.id(), e.id));
    }
  }

  // ── Entry drag-and-drop reordering (native HTML5 DnD) ─────────────────────
  protected readonly dragEntryIndex = signal<number | null>(null);
  protected readonly dragOverEntryIndex = signal<number | null>(null);

  protected onEntryDragStart(event: DragEvent, index: number): void {
    this.dragEntryIndex.set(index);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', String(index));
    }
  }

  protected onEntryDragOver(event: DragEvent, index: number): void {
    if (this.dragEntryIndex() === null) {
      return;
    }
    event.preventDefault();
    this.dragOverEntryIndex.set(index);
  }

  protected onEntryDragEnd(): void {
    this.dragEntryIndex.set(null);
    this.dragOverEntryIndex.set(null);
  }

  protected onEntryDrop(event: DragEvent, index: number): void {
    event.preventDefault();
    const from = this.dragEntryIndex();
    this.dragEntryIndex.set(null);
    this.dragOverEntryIndex.set(null);
    if (from === null || from === index) {
      return;
    }
    this.reorder(from, index);
  }

  /** Move an entry, optimistically renumber positions, then persist the changes. */
  private reorder(from: number, to: number): void {
    const detail = this.plan();
    if (!detail) {
      return;
    }
    const list = [...this.entries()];
    const [moved] = list.splice(from, 1);
    list.splice(to, 0, moved);
    const updates = list
      .map((e, i) => ({ e, i }))
      .filter(({ e, i }) => e.id && (e.position ?? i) !== i)
      .map(({ e, i }) => ({
        id: e.id!,
        input: { recipeId: e.recipeId, label: e.label, position: i } as PlanningMealPlanEntryInput,
      }));
    this.plan.set({ ...detail, entries: list.map((e, i) => ({ ...e, position: i })) });
    if (updates.length) {
      this.persistPositions(updates, 0);
    }
  }

  private persistPositions(
    updates: { id: string; input: PlanningMealPlanEntryInput }[],
    i: number,
  ): void {
    const u = updates[i];
    this.api.updateMealPlanEntry(this.id(), u.id, u.input).subscribe({
      next: (detail) => {
        if (i < updates.length - 1) {
          this.persistPositions(updates, i + 1);
        } else {
          this.plan.set(detail);
        }
      },
      error: (err: ApiError) => {
        this.error(err);
        this.load();
      },
    });
  }

  protected openShare(): void {
    this.shareOpen.set(true);
    this.api.listMealPlanShares(this.id()).subscribe((s) => this.shares.set(s));
  }

  protected doShare(req: ShareRequest): void {
    this.sharing.set(true);
    this.api.shareMealPlan(this.id(), { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        this.toast('share.shared');
        this.api.listMealPlanShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => {
        this.sharing.set(false);
        this.error(err);
      },
    });
  }

  protected doUnshare(userId: string): void {
    this.api.unshareMealPlan(this.id(), userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listMealPlanShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('mealPlans.deleteConfirmHeader'),
      message: this.translate.instant('mealPlans.deleteConfirm'),
      icon: 'pi pi-exclamation-triangle',
      acceptButtonStyleClass: 'p-button-danger',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteMealPlan(this.id()).subscribe({
          next: () => {
            this.toast('mealPlans.deleted');
            void this.router.navigate(['/app/meal-plans']);
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  /** Open the "create shopping list" dialog, pre-filling the name with the plan's. */
  protected openCreateList(): void {
    this.newListName = this.plan()?.name ?? '';
    this.createListOpen.set(true);
  }

  /** Create a shopping list from this meal plan in a single call, then navigate to it. */
  protected createShoppingList(): void {
    const planId = this.id();
    if (!planId || this.creatingList()) {
      return;
    }
    const name = this.newListName.trim();
    this.creatingList.set(true);
    this.shoppingListsApi
      .createShoppingListFromMealPlan(planId, name ? { name } : undefined)
      .subscribe({
        next: (result) => {
          this.creatingList.set(false);
          this.createListOpen.set(false);
          this.messages.add({
            severity: 'success',
            summary: this.translate.instant('toast.success'),
            detail: this.translate.instant('shoppingLists.addedCount', {
              count: result.addedCount ?? 0,
            }),
          });
          if (result.list?.id) {
            void this.router.navigate(['/app/shopping-lists', result.list.id]);
          }
        },
        error: (err: ApiError) => {
          // Name conflicts (400 shopping-list-name-conflict) keep the dialog open
          // so the user can pick another name; apiErrorMessage localizes the code.
          this.creatingList.set(false);
          this.error(err);
        },
      });
  }

  private mutate(obs: Observable<PlanningMealPlanDetail>): void {
    obs.subscribe({
      next: (detail) => this.plan.set(detail),
      error: (err: ApiError) => this.error(err),
    });
  }

  private load(): void {
    this.loading.set(true);
    this.api.getMealPlan(this.id()).subscribe({
      next: (p) => {
        this.plan.set(p);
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
