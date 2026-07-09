import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';
import { ToggleSwitch } from 'primeng/toggleswitch';
import { InputNumber } from 'primeng/inputnumber';
import { Checkbox } from 'primeng/checkbox';
import { Skeleton } from 'primeng/skeleton';
import { SelectButton } from 'primeng/selectbutton';

import {
  MealPlansService,
  PlanningMealPlan,
  PlanningShoppingList,
  RecipesRecipeWithRelations,
  ShoppingListsService,
  WishlistWishListDetail,
  WishlistWishListItem,
  WishlistWishListItemInput,
  WishListsService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';
import { SharingStatusComponent } from '@shared/components/sharing-status/sharing-status.component';
import { canEdit, isOwner } from '@shared/utils/permission';
import { RecipePickerDialogComponent } from '../recipes/recipe-picker-dialog.component';

type WishView = 'active' | 'done';

@Component({
  selector: 'app-wish-list-detail',
  imports: [
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Textarea,
    ToggleSwitch,
    InputNumber,
    Checkbox,
    Skeleton,
    SelectButton,
    CardMenuComponent,
    OwnerBadgeComponent,
    SharingStatusComponent,
    RecipePickerDialogComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './wish-list-detail.component.html',
})
export class WishListDetailComponent implements OnInit {
  private readonly api = inject(WishListsService);
  private readonly mealPlansApi = inject(MealPlansService);
  private readonly shoppingListsApi = inject(ShoppingListsService);
  private readonly language = inject(LanguageService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly id = input.required<string>();

  protected readonly list = signal<WishlistWishListDetail | null>(null);
  protected readonly loading = signal(false);
  /** Which slice of wishes is shown: active ("to do") or fulfilled ("done"). */
  protected readonly view = signal<WishView>('active');
  protected readonly viewOptions = computed(() => {
    this.language.current();
    const l = this.list();
    const done = l?.fulfilledCount ?? 0;
    const todo = l?.itemCount ?? 0;
    return [
      { label: `${this.translate.instant('wishLists.tabActive')} (${todo})`, value: 'active' as WishView },
      { label: `${this.translate.instant('wishLists.tabDone')} (${done})`, value: 'done' as WishView },
    ];
  });

  protected readonly owner = computed(() => isOwner(this.list()?.permission));
  protected readonly editable = computed(() => canEdit(this.list()?.permission));
  protected readonly archived = computed(() => !!this.list()?.archivedAt);
  protected readonly items = computed(() => this.list()?.items ?? []);

  // ── Add wish (free text + optional note; recipes via the picker) ──────────
  protected newLabel = '';
  protected newNote = '';
  protected readonly recipePickerOpen = signal(false);
  /** Recipe ids already in the list (active or done) — marked in the picker. */
  protected readonly listRecipeIds = computed(() =>
    this.items()
      .map((i) => i.recipeId)
      .filter((rid): rid is string => !!rid),
  );

  // ── Edit wish dialog ──────────────────────────────────────────────────────
  protected readonly editOpen = signal(false);
  protected readonly editTarget = signal<WishlistWishListItem | null>(null);
  protected editLabel = '';
  protected editNote = '';
  protected readonly savingItem = signal(false);

  // ── Edit list metadata dialog ─────────────────────────────────────────────
  protected readonly editListOpen = signal(false);
  protected readonly savingMeta = signal(false);
  protected editName = '';
  protected editDescription = '';
  protected editFamilyPrivate = false;

  // ── Gateway dialogs (to meal plan / to shopping list) ─────────────────────
  protected readonly gatewayItem = signal<WishlistWishListItem | null>(null);
  protected readonly mealPlanPickerOpen = signal(false);
  protected readonly shoppingListPickerOpen = signal(false);
  protected readonly gatewaySearch = signal('');
  protected readonly gatewayFulfill = signal(false);
  protected gatewayServings: number | null = null;
  protected readonly mealPlanTargets = signal<PlanningMealPlan[]>([]);
  protected readonly shoppingListTargets = signal<PlanningShoppingList[]>([]);
  protected readonly targetsLoading = signal(false);
  private filterByName<T extends { name?: string }>(list: T[]): T[] {
    const q = this.gatewaySearch().trim().toLowerCase();
    return q ? list.filter((t) => (t.name ?? '').toLowerCase().includes(q)) : list;
  }
  protected readonly filteredMealPlans = computed(() => this.filterByName(this.mealPlanTargets()));
  protected readonly filteredShoppingLists = computed(() => this.filterByName(this.shoppingListTargets()));

  ngOnInit(): void {
    this.load();
  }

  protected onViewChange(v: WishView): void {
    this.view.set(v);
    this.load();
  }

  private load(): void {
    this.loading.set(true);
    this.api.getWishList(this.id(), this.view() === 'done').subscribe({
      next: (l) => {
        this.list.set(l);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  /** Refetch the current view (no full-page spinner) after a mutation. */
  private refresh(): void {
    this.api.getWishList(this.id(), this.view() === 'done').subscribe({ next: (l) => this.list.set(l) });
  }

  protected formatDate(iso?: string): string {
    return iso
      ? new Date(iso).toLocaleDateString(this.language.current(), {
          day: 'numeric',
          month: 'short',
          year: 'numeric',
        })
      : '';
  }

  // ── Add wish ──────────────────────────────────────────────────────────────
  protected addFreeText(): void {
    const label = this.newLabel.trim();
    if (!label) {
      return;
    }
    this.api.addWishListItem(this.id(), { label, note: this.newNote.trim() || undefined }).subscribe({
      next: (d) => {
        this.list.set(d);
        this.newLabel = '';
        this.newNote = '';
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openRecipePicker(): void {
    this.recipePickerOpen.set(true);
  }

  protected addRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    // The picker stays open so several recipes can be added in a row.
    this.api.addWishListItem(this.id(), { recipeId: r.id }).subscribe({
      next: (d) => this.list.set(d),
      error: (err: ApiError) => this.error(err),
    });
  }

  // ── Fulfill / reactivate ──────────────────────────────────────────────────
  protected toggleFulfill(item: WishlistWishListItem): void {
    if (!item.id || !this.editable()) {
      return;
    }
    const wasFulfilled = !!item.fulfilledAt;
    const req = wasFulfilled
      ? this.api.unfulfillWishListItem(this.id(), item.id)
      : this.api.fulfillWishListItem(this.id(), item.id);
    req.subscribe({
      // The item leaves the current view, so refetch to sync items + counts.
      next: () => {
        this.refresh();
        this.toast(wasFulfilled ? 'wishLists.wishReactivated' : 'wishLists.wishFulfilled');
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  // ── Edit / remove wish ────────────────────────────────────────────────────
  protected openEditWish(item: WishlistWishListItem): void {
    this.editTarget.set(item);
    this.editLabel = item.label ?? '';
    this.editNote = item.note ?? '';
    this.editOpen.set(true);
  }

  protected saveWish(): void {
    const item = this.editTarget();
    if (!item?.id || this.savingItem()) {
      return;
    }
    // Preserve the wish kind: recipe wishes keep their recipeId, free-text keep the label.
    const input: WishlistWishListItemInput = item.recipeId
      ? { recipeId: item.recipeId, note: this.editNote.trim() || undefined }
      : { label: this.editLabel.trim(), note: this.editNote.trim() || undefined };
    if (!item.recipeId && !input.label) {
      return;
    }
    this.savingItem.set(true);
    this.api.updateWishListItem(this.id(), item.id, input).subscribe({
      next: (d) => {
        this.savingItem.set(false);
        this.editOpen.set(false);
        this.list.set(d);
        this.toast('wishLists.itemUpdated');
      },
      error: (err: ApiError) => {
        this.savingItem.set(false);
        this.error(err);
      },
    });
  }

  protected confirmRemoveWish(item: WishlistWishListItem): void {
    if (!item.id) {
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('wishLists.removeConfirmHeader'),
      message: this.translate.instant('wishLists.removeConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.removeWishListItem(this.id(), item.id!).subscribe({
          next: (d) => {
            this.list.set(d);
            this.toast('wishLists.removed');
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  /** Per-wish action menu. Gateways are recipe-only and hidden for private recipes. */
  protected menuItems(item: WishlistWishListItem): CardMenuItem[] {
    const menu: CardMenuItem[] = [];
    const gateways = !!item.recipeId && item.recipeAccessible !== false && !item.fulfilledAt;
    if (this.editable()) {
      menu.push({ label: this.translate.instant('wishLists.editWish'), icon: 'pi pi-pencil', action: () => this.openEditWish(item) });
    }
    if (this.editable() && gateways) {
      menu.push({ label: this.translate.instant('wishLists.addToMealPlan'), icon: 'pi pi-calendar', action: () => this.openMealPlanPicker(item) });
      menu.push({ label: this.translate.instant('wishLists.addToShoppingList'), icon: 'pi pi-shopping-cart', action: () => this.openShoppingListPicker(item) });
    }
    if (this.editable()) {
      menu.push({ label: this.translate.instant('common.delete'), icon: 'pi pi-trash', danger: true, separatorBefore: menu.length > 0, action: () => this.confirmRemoveWish(item) });
    }
    return menu;
  }

  // ── Gateways ──────────────────────────────────────────────────────────────
  private mayEditTarget(t: PlanningMealPlan | PlanningShoppingList): boolean {
    return (t.source ?? 'mine') === 'mine' || canEdit(t.permission);
  }

  protected openMealPlanPicker(item: WishlistWishListItem): void {
    this.gatewayItem.set(item);
    this.gatewaySearch.set('');
    this.gatewayFulfill.set(false);
    this.mealPlanTargets.set([]);
    this.mealPlanPickerOpen.set(true);
    this.targetsLoading.set(true);
    this.mealPlansApi.listMealPlans(false).subscribe({
      next: (p) => {
        this.mealPlanTargets.set(p.filter((x) => this.mayEditTarget(x)));
        this.targetsLoading.set(false);
      },
      error: () => this.targetsLoading.set(false),
    });
  }

  protected openShoppingListPicker(item: WishlistWishListItem): void {
    this.gatewayItem.set(item);
    this.gatewaySearch.set('');
    this.gatewayFulfill.set(false);
    this.gatewayServings = null;
    this.shoppingListTargets.set([]);
    this.shoppingListPickerOpen.set(true);
    this.targetsLoading.set(true);
    this.shoppingListsApi.listShoppingLists(false).subscribe({
      next: (l) => {
        this.shoppingListTargets.set(l.filter((x) => this.mayEditTarget(x)));
        this.targetsLoading.set(false);
      },
      error: () => this.targetsLoading.set(false),
    });
  }

  protected sendToMealPlan(plan: PlanningMealPlan): void {
    const item = this.gatewayItem();
    if (!item?.id || !plan.id) {
      return;
    }
    this.api.addWishToMealPlan(this.id(), item.id, plan.id, this.gatewayFulfill()).subscribe({
      next: () => {
        this.mealPlanPickerOpen.set(false);
        this.toast('wishLists.addedToMealPlan');
        this.refresh();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected sendToShoppingList(sl: PlanningShoppingList): void {
    const item = this.gatewayItem();
    if (!item?.id || !sl.id) {
      return;
    }
    const servings = this.gatewayServings && this.gatewayServings > 0 ? this.gatewayServings : undefined;
    this.api.addWishToShoppingList(this.id(), item.id, sl.id, servings, this.gatewayFulfill()).subscribe({
      next: (res) => {
        this.shoppingListPickerOpen.set(false);
        this.messages.add({
          severity: 'success',
          summary: this.translate.instant('toast.success'),
          detail: this.translate.instant('wishLists.addedToShoppingList', { count: res.addedCount ?? 0 }),
        });
        this.refresh();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  // ── Edit list metadata ────────────────────────────────────────────────────
  protected openEditList(): void {
    const l = this.list();
    if (!l) {
      return;
    }
    this.editName = l.name ?? '';
    this.editDescription = l.description ?? '';
    this.editFamilyPrivate = !!l.familyPrivate;
    this.editListOpen.set(true);
  }

  protected saveList(): void {
    const name = this.editName.trim();
    if (!name || this.savingMeta()) {
      return;
    }
    this.savingMeta.set(true);
    this.api
      .updateWishList(this.id(), {
        name,
        description: this.editDescription.trim() || undefined,
        familyPrivate: this.editFamilyPrivate,
      })
      .subscribe({
        next: (detail) => {
          this.savingMeta.set(false);
          this.editListOpen.set(false);
          this.list.set(detail);
          this.toast('wishLists.updated');
        },
        error: (err: ApiError) => {
          this.savingMeta.set(false);
          this.error(err);
        },
      });
  }

  protected toggleArchive(): void {
    const id = this.id();
    const req = this.archived() ? this.api.unarchiveWishList(id) : this.api.archiveWishList(id);
    req.subscribe({
      next: (detail) => {
        this.list.set(detail);
        this.toast(this.archived() ? 'wishLists.archived' : 'wishLists.restored');
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('wishLists.deleteConfirmHeader'),
      message: this.translate.instant('wishLists.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteWishList(this.id()).subscribe({
          next: () => {
            this.toast('wishLists.deleted');
            void this.router.navigate(['/app/wish-lists']);
          },
          error: (err: ApiError) => this.error(err),
        }),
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
