import { Location } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Observable } from 'rxjs';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Checkbox } from 'primeng/checkbox';
import { DatePicker } from 'primeng/datepicker';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { InputNumber } from 'primeng/inputnumber';
import { Skeleton } from 'primeng/skeleton';
import { Textarea } from 'primeng/textarea';

import {
  MealPlansService,
  PlanningMealPlanDetail,
  PlanningMealPlanEntry,
  PlanningMealPlanShare,
  RecipesRecipeWithRelations,
  RecipesService,
  ShoppingListsService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { FamiliesStore } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { ShareEntry, ShareRequest } from '@shared/components/share-dialog/share-types';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { ShareSummaryComponent } from '@shared/components/share-summary/share-summary.component';
import { ShareDialogComponent } from '@shared/components/share-dialog/share-dialog.component';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { absoluteUrl } from '@shared/utils/url';
import { canEdit, isOwner } from '@shared/utils/permission';
import { RecipeCoverComponent } from '../recipes/recipe-cover.component';
import { RecipePickerDialogComponent } from '../recipes/recipe-picker-dialog.component';

@Component({
  selector: 'app-meal-plan-detail',
  imports: [
    FamilySharesSelectComponent,
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Checkbox,
    DatePicker,
    Dialog,
    InputText,
    InputNumber,
    Skeleton,
    Textarea,
    CardMenuComponent,
    ShareDialogComponent,
    ShareSummaryComponent,
    UserAvatarComponent,
    RecipeCoverComponent,
    RecipePickerDialogComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './meal-plan-detail.component.html',
})
export class MealPlanDetailComponent implements OnInit {
  private readonly api = inject(MealPlansService);
  private readonly shoppingListsApi = inject(ShoppingListsService);
  private readonly recipesApi = inject(RecipesService);
  private readonly router = inject(Router);
  private readonly location = inject(Location);

  /** Go back to the previous in-app page, falling back to the meal-plan list. */
  protected goBack(): void {
    if (history.length > 1) {
      this.location.back();
    } else {
      void this.router.navigate(['/app/meal-plans']);
    }
  }
  private readonly route = inject(ActivatedRoute);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  private readonly language = inject(LanguageService);

  /** Set from `?share=1` (quick action from the list) to auto-open the share dialog once loaded. */
  private autoShare = false;

  readonly id = input.required<string>();

  /** Absolute URL of this page, offered for copy / native share. */
  protected readonly shareUrl = computed(() => absoluteUrl('/app/meal-plans/' + this.id()));

  protected readonly plan = signal<PlanningMealPlanDetail | null>(null);
  protected readonly loading = signal(false);
  /** Recipes of the plan's entries, fetched by id (entries carry only id/title). */
  private readonly entryRecipes = signal<Record<string, RecipesRecipeWithRelations>>({});
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<PlanningMealPlanShare[]>([]);
  protected readonly createListOpen = signal(false);
  protected readonly creatingList = signal(false);
  protected readonly pickerOpen = signal(false);
  protected newListName = '';

  /** Entry currently open in the edit dialog. */
  protected readonly editEntry = signal<PlanningMealPlanEntry | null>(null);
  /** Editable copies of the entry fields while the dialog is open. */
  protected editServings: number | null = null;
  protected editDate: Date | null = null;

  protected readonly owner = computed(() => isOwner(this.plan()?.permission));
  protected readonly editable = computed(() => canEdit(this.plan()?.permission));

  private readonly families = inject(FamiliesStore);
  /** Groups the plan is shared with; empty = private. */
  protected readonly editFamilyIds = signal<string[]>([]);
  /**
   * Family grants are the owner's call — an edit-permission recipient gets a 403.
   * Hide the selector and omit the field for everyone else.
   */
  protected readonly canShareFamilies = computed(
    () => this.owner() && this.families.families().length > 0,
  );

  // ── Family grants on the share dialog (per-group toggles) ─────────────────
  protected readonly shareFamilyIds = signal<string[]>([]);
  protected readonly familySharing = signal(false);

  private reloadFamilyShares(): void {
    this.api.listMealPlanFamilyShares(this.id()).subscribe({
      next: (ids) => this.shareFamilyIds.set(ids ?? []),
      error: () => {},
    });
  }

  /** Grant/revoke one group. Both endpoints are idempotent and return 204. */
  protected onGrantFamily(familyId: string): void {
    this.mutateFamilyShare(this.api.shareMealPlanWithFamily(this.id(), familyId));
  }

  protected onRevokeFamily(familyId: string): void {
    this.mutateFamilyShare(this.api.unshareMealPlanFromFamily(this.id(), familyId));
  }

  private mutateFamilyShare(req: Observable<unknown>): void {
    this.familySharing.set(true);
    req.subscribe({
      next: () => {
        this.familySharing.set(false);
        this.reloadFamilyShares();
      },
      error: (err: ApiError) => {
        this.familySharing.set(false);
        this.error(err);
        this.reloadFamilyShares();
      },
    });
  }
  protected readonly archived = computed(() => !!this.plan()?.archivedAt);
  /**
   * Entries ordered by their scheduled time (ascending); unscheduled entries
   * sink to the bottom, ordered by creation. Ordering is date-driven now — the
   * backend no longer relies on a manual position.
   */
  protected readonly entries = computed(() =>
    [...(this.plan()?.entries ?? [])].sort((a, b) => {
      if (a.scheduledAt && b.scheduledAt) {
        return a.scheduledAt.localeCompare(b.scheduledAt);
      }
      if (a.scheduledAt) {
        return -1;
      }
      if (b.scheduledAt) {
        return 1;
      }
      return (a.createdAt ?? '').localeCompare(b.createdAt ?? '');
    }),
  );
  /** recipeId → full recipe, so entries (which only carry id/title) can show a cover. */
  protected readonly recipesById = this.entryRecipes.asReadonly();
  /** Recipe ids already in the plan — highlighted in the picker. */
  protected readonly addedRecipeIds = computed(() =>
    (this.plan()?.entries ?? [])
      .map((e) => e.recipeId)
      .filter((id): id is string => !!id),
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
    this.families.ensureLoaded();
    this.autoShare = this.route.snapshot.queryParamMap.get('share') === '1';
    this.load();
  }

  /**
   * Fetch each entry's recipe once, for its cover and servings. The previous
   * approach listed the *caller's own* recipes, so a family member viewing someone
   * else's plan resolved nothing and saw no covers.
   */
  private loadEntryRecipes(plan: PlanningMealPlanDetail): void {
    for (const e of plan.entries ?? []) {
      const id = e.recipeId;
      if (!id || e.recipeAccessible === false || this.entryRecipes()[id]) {
        continue;
      }
      this.recipesApi.getRecipe(id).subscribe({
        next: (r) => this.entryRecipes.update((m) => ({ ...m, [id]: r })),
        error: () => {},
      });
    }
  }

  protected recipeFor(id?: string): RecipesRecipeWithRelations | null {
    return id ? this.recipesById()[id] ?? null : null;
  }

  /** Add a recipe entry picked from the search dialog (ordering is date-driven now). */
  protected onPickRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    this.mutate(this.api.addMealPlanEntry(this.id(), { recipeId: r.id }));
  }

  /** Add a free-text entry (offered by the picker when a search has no match). */
  protected onPickFreeText(label: string): void {
    const text = label.trim();
    if (!text) {
      return;
    }
    this.mutate(this.api.addMealPlanEntry(this.id(), { label: text }));
  }

  /** The underlying recipe's own servings (shown as placeholder / fallback chip). */
  protected recipeServings(e: PlanningMealPlanEntry): number | undefined {
    return this.recipeFor(e.recipeId)?.servings;
  }

  /** Open the edit dialog for an entry, seeding the temp fields from its current values. */
  protected openEdit(e: PlanningMealPlanEntry): void {
    this.editEntry.set(e);
    this.editServings = e.servings ?? null;
    this.editDate = e.scheduledAt ? new Date(e.scheduledAt) : null;
  }

  /** Save the edited servings + date via a full PUT, then close the dialog. */
  protected saveEdit(): void {
    const e = this.editEntry();
    if (!e?.id) {
      return;
    }
    const servings = this.editServings && this.editServings > 0 ? this.editServings : null;
    this.mutate(
      this.api.updateMealPlanEntry(this.id(), e.id, {
        recipeId: e.recipeId,
        label: e.label,
        scheduledAt: this.editDate ? this.editDate.toISOString() : undefined,
        servings: servings as number | undefined,
      }),
    );
    this.editEntry.set(null);
  }

  protected removeEntry(e: PlanningMealPlanEntry): void {
    if (e.id) {
      this.mutate(this.api.removeMealPlanEntry(this.id(), e.id));
    }
  }

  /** Locale-aware date+time for the entry chip. */
  protected formatDateTime(iso?: string): string {
    return iso
      ? new Date(iso).toLocaleString(this.language.current(), {
          day: 'numeric',
          month: 'short',
          hour: '2-digit',
          minute: '2-digit',
        })
      : '';
  }

  /** Entry ids with an in-flight cooked toggle (checkbox shows the target, disabled). */
  protected readonly pendingCooked = signal<ReadonlySet<string>>(new Set());
  protected cookedPending(e: PlanningMealPlanEntry): boolean {
    return !!e.id && this.pendingCooked().has(e.id);
  }
  /** Optimistic checkbox state: the toggled target while pending, else the real value. */
  protected cookedChecked(e: PlanningMealPlanEntry): boolean {
    return this.cookedPending(e) ? !e.cooked : !!e.cooked;
  }
  private setCookedPending(id: string, on: boolean): void {
    const next = new Set(this.pendingCooked());
    on ? next.add(id) : next.delete(id);
    this.pendingCooked.set(next);
  }

  /**
   * Toggle the shared "cooked" checkbox via the lightweight status patch
   * (cooked is not part of MealPlanEntryInput, so it survives structural edits).
   */
  protected toggleCooked(e: PlanningMealPlanEntry, cooked: boolean): void {
    const id = e.id;
    if (!id || !this.editable() || this.cookedPending(e)) {
      return;
    }
    this.setCookedPending(id, true);
    this.api.patchMealPlanEntry(this.id(), id, { cooked }).subscribe({
      next: (detail) => {
        this.setCookedPending(id, false);
        this.plan.set(detail);
      },
      error: (err: ApiError) => {
        this.setCookedPending(id, false);
        this.error(err);
      },
    });
  }

  /**
   * Secondary header actions. The primary CTA and the archive toggle stay visible;
   * sharing is also reachable from the summary line under the title.
   */
  protected readonly menuItems = computed<CardMenuItem[]>(() => {
    this.language.current(); // re-translate the labels on language change
    const items: CardMenuItem[] = [];
    // Recipients get the dialog too, but link-only: they may pass the page on,
    // not see or change who has access.
    items.push({
      label: this.translate.instant('share.title'),
      icon: 'pi pi-share-alt',
      action: () => this.openShare(),
    });
    if (this.editable()) {
      items.push({
        label: this.translate.instant('common.edit'),
        icon: 'pi pi-pencil',
        action: () => this.openEditPlan(),
      });
    }
    if (this.owner()) {
      items.push({
        label: this.translate.instant('common.delete'),
        icon: 'pi pi-trash',
        danger: true,
        separatorBefore: true,
        action: () => this.confirmDelete(),
      });
    }
    return items;
  });

  /** "Updated" timestamp: date + time, since a list can change several times a day. */
  protected formatUpdated(iso?: string): string {
    return iso
      ? new Date(iso).toLocaleString(this.language.current(), {
          day: 'numeric',
          month: 'short',
          year: 'numeric',
          hour: '2-digit',
          minute: '2-digit',
        })
      : '';
  }

  /** User + family grants, loaded with the page and refreshed after each mutation. */
  private loadShareState(): void {
    this.reloadFamilyShares();
    this.api.listMealPlanShares(this.id()).subscribe((s) => this.shares.set(s));
  }

  protected openShare(): void {
    this.shareOpen.set(true);
  }

  protected doShare(req: ShareRequest): void {
    this.sharing.set(true);
    this.api.shareMealPlan(this.id(), { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        // A permission change is not a new share — stay quiet.
        if (!req.update) {
          this.toast('share.shared');
        }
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

  // ── Edit plan metadata (name / description / familyPrivate) ───────────────
  protected readonly editOpen = signal(false);
  protected readonly savingMeta = signal(false);
  protected editName = '';
  protected editDescription = '';

  protected openEditPlan(): void {
    const p = this.plan();
    if (!p) {
      return;
    }
    this.editName = p.name ?? '';
    this.editDescription = p.description ?? '';
    this.editFamilyIds.set(p.familyIds ?? []);
    this.editOpen.set(true);
  }

  protected savePlan(): void {
    const name = this.editName.trim();
    if (!name || this.savingMeta()) {
      return;
    }
    this.savingMeta.set(true);
    this.api
      .updateMealPlan(this.id(), {
        name,
        description: this.editDescription.trim() || undefined,
        // Omitted for non-owners: the backend 403s, and [] would revoke every grant.
        ...(this.canShareFamilies() ? { familyIds: this.editFamilyIds() } : {}),
      })
      .subscribe({
        next: (detail) => {
          this.savingMeta.set(false);
          this.editOpen.set(false);
          this.plan.set(detail);
          this.toast('mealPlans.updated');
        },
        error: (err: ApiError) => {
          this.savingMeta.set(false);
          this.error(err);
        },
      });
  }

  /** Archive or restore the plan; the endpoint returns the refreshed detail. */
  protected toggleArchive(): void {
    const id = this.id();
    const req = this.archived() ? this.api.unarchiveMealPlan(id) : this.api.archiveMealPlan(id);
    req.subscribe({
      next: (detail) => {
        this.plan.set(detail);
        this.toast(this.archived() ? 'mealPlans.archived' : 'mealPlans.restored');
      },
      // A 400 meal-plan-name-conflict on restore is surfaced with its localized message.
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('mealPlans.deleteConfirmHeader'),
      message: this.translate.instant('mealPlans.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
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
        this.loadEntryRecipes(p);
        this.loading.set(false);
        // The header summarizes who has access, so the grants are page data now —
        // not something the share dialog fetches on open. Owner-only: recipients
        // must not learn who else the owner shared with.
        if (this.owner()) {
          this.loadShareState();
        }
        if (this.autoShare && this.owner()) {
          this.autoShare = false;
          this.openShare();
        }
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
