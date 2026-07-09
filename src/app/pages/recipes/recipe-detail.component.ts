import { ChangeDetectionStrategy, Component, computed, effect, inject, input, OnInit, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { RouterLink, Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Observable } from 'rxjs';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';

import {
  RecipesRecipeImage,
  RecipesRecipeIngredient,
  RecipesRecipeShare,
  RecipesRecipeWithRelations,
  RecipesService,
  RecipeSharingService,
} from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { apiErrorMessage } from '@core/i18n/error-message';
import { canEdit } from '@shared/utils/permission';
import { environment } from '@environments/environment';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import {
  ShareEntry,
  SharePanelComponent,
  ShareRequest,
} from '@shared/components/share-panel/share-panel.component';
import { VocabService } from '@shared/vocab/vocab.service';
import { LanguageService } from '@core/i18n/language.service';
import { RecipeDetailSkeletonComponent } from './recipe-detail-skeleton.component';
import { RecipeCoverComponent } from './recipe-cover.component';
import { CookIngredientLine, RecipeCookModeComponent } from './recipe-cook-mode.component';
import { AddTargetKind, RecipeAddTargetDialogComponent } from './recipe-add-target-dialog.component';

/** An ingredient whose quantity has been scaled to the selected servings. */
export interface ScaledIngredient extends RecipesRecipeIngredient {
  displayQuantity: string | null;
}

/** A nutrition macro row for the discreet nutrition panel. */
interface NutrientRow {
  key: string;
  labelKey: string;
  value: number;
  unit: string;
}

/** A time row (minutes) for the durations panel. */
interface TimeRow {
  key: string;
  labelKey: string;
  value: number;
}

@Component({
  selector: 'app-recipe-detail',
  imports: [
    RouterLink,
    DatePipe,
    TranslatePipe,
    ButtonModule,
    Dialog,
    RecipeDetailSkeletonComponent,
    AuthImageComponent,
    LibraryThumbComponent,
    SharePanelComponent,
    UserAvatarComponent,
    RecipeCoverComponent,
    RecipeCookModeComponent,
    RecipeAddTargetDialogComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-detail.component.html',
})
export class RecipeDetailComponent implements OnInit {
  private readonly recipesApi = inject(RecipesService);
  private readonly sharingApi = inject(RecipeSharingService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  protected readonly vocab = inject(VocabService);
  protected readonly language = inject(LanguageService);
  private readonly authService = inject(AuthService);

  readonly id = input.required<string>();

  protected readonly recipe = signal<RecipesRecipeWithRelations | null>(null);
  /** Viewer's effective permission on this recipe ('owner' | 'edit' | 'read'). */
  protected readonly permission = signal<string | undefined>(undefined);
  protected readonly loading = signal(false);
  protected readonly copying = signal(false);
  protected readonly exporting = signal(false);

  /** The viewer owns the recipe (empty permission = the owner's own read). */
  protected readonly owns = computed(() => {
    const p = this.permission();
    return !p || p === 'owner';
  });
  /** The viewer may edit (owner or an 'edit' share grant). */
  protected readonly mayEdit = computed(() => this.owns() || canEdit(this.permission()));
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<RecipesRecipeShare[]>([]);

  /** Servings selected via the scaler; drives ingredient quantity scaling. */
  protected readonly selectedServings = signal(1);
  protected readonly cookMode = signal(false);
  protected readonly timesOpen = signal(false);
  protected readonly nutritionOpen = signal(false);
  protected readonly addOpen = signal(false);
  protected readonly addKind = signal<AddTargetKind>('list');

  constructor() {
    // Reset the servings scaler to the recipe's own base whenever a recipe loads.
    effect(() => {
      const base = this.recipe()?.servings ?? 0;
      this.selectedServings.set(base > 0 ? base : 1);
    });
  }

  protected readonly mediaImages = computed(() =>
    (this.recipe()?.images ?? []).filter((img) => img.role !== 'video' && img.role !== 'cover'),
  );

  protected readonly mediaVideos = computed(() =>
    (this.recipe()?.images ?? []).filter((img) => img.role === 'video'),
  );

  protected readonly orderedSteps = computed(() =>
    [...(this.recipe()?.steps ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );

  protected readonly orderedUtensils = computed(() =>
    [...(this.recipe()?.utensils ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );

  /** The recipe's base servings, or 0 when unset (no scaling then). */
  protected readonly baseServings = computed(() => this.recipe()?.servings ?? 0);

  /** Whether the servings scaler should be shown (needs a base to scale from). */
  protected readonly canScale = computed(() => this.baseServings() > 0);

  /** Ingredients sorted by position, with quantities scaled to {@link selectedServings}. */
  protected readonly scaledIngredients = computed<ScaledIngredient[]>(() => {
    const base = this.baseServings();
    const factor = base > 0 ? this.selectedServings() / base : 1;
    return [...(this.recipe()?.ingredients ?? [])]
      .sort((a, b) => (a.position ?? 0) - (b.position ?? 0))
      .map((ing) => ({
        ...ing,
        displayQuantity:
          ing.quantity != null ? this.formatQuantity(ing.quantity * factor) : null,
      }));
  });

  /** Plain-text ingredient lines for the full-screen cook mode. */
  protected readonly cookIngredientLines = computed<CookIngredientLine[]>(() =>
    this.scaledIngredients().map((ing, i) => {
      const parts = [
        ing.displayQuantity ?? '',
        this.vocab.unitLabel(ing.unit) ?? '',
        ing.name ?? '',
      ].filter((p) => p.trim());
      return { key: ing.id ?? String(i), text: parts.join(' '), ingredientId: ing.ingredientId };
    }),
  );

  /** Nutrition macros present on the recipe, as displayable rows. */
  protected readonly nutrients = computed<NutrientRow[]>(() => {
    const r = this.recipe();
    if (!r) {
      return [];
    }
    const rows: NutrientRow[] = [
      { key: 'calories', labelKey: 'recipes.nutrition.calories', value: r.caloriesKcal ?? NaN, unit: 'kcal' },
      { key: 'protein', labelKey: 'recipes.nutrition.protein', value: r.proteinG ?? NaN, unit: 'g' },
      { key: 'carbs', labelKey: 'recipes.nutrition.carbs', value: r.carbsG ?? NaN, unit: 'g' },
      { key: 'sugar', labelKey: 'recipes.nutrition.sugar', value: r.sugarG ?? NaN, unit: 'g' },
      { key: 'fat', labelKey: 'recipes.nutrition.fat', value: r.fatG ?? NaN, unit: 'g' },
      { key: 'saturatedFat', labelKey: 'recipes.nutrition.saturatedFat', value: r.saturatedFatG ?? NaN, unit: 'g' },
      { key: 'fiber', labelKey: 'recipes.nutrition.fiber', value: r.fiberG ?? NaN, unit: 'g' },
      { key: 'salt', labelKey: 'recipes.nutrition.salt', value: r.saltG ?? NaN, unit: 'g' },
    ];
    return rows.filter((row) => Number.isFinite(row.value));
  });

  /** Prep/cook/rest/total times present on the recipe, as displayable rows. */
  protected readonly times = computed<TimeRow[]>(() => {
    const r = this.recipe();
    if (!r) {
      return [];
    }
    const rows: TimeRow[] = [
      { key: 'prep', labelKey: 'recipes.times.prep', value: r.prepTimeMinutes ?? NaN },
      { key: 'cook', labelKey: 'recipes.times.cook', value: r.cookTimeMinutes ?? NaN },
      { key: 'rest', labelKey: 'recipes.times.rest', value: r.restTimeMinutes ?? NaN },
      { key: 'total', labelKey: 'recipes.times.total', value: r.totalTimeMinutes ?? NaN },
    ];
    return rows.filter((row) => Number.isFinite(row.value) && row.value > 0);
  });

  /** Whether the nutrition panel has anything to show (macros or scores). */
  protected readonly hasNutrition = computed(() => {
    const r = this.recipe();
    return this.nutrients().length > 0 || !!r?.nutriScore || !!r?.greenScore;
  });

  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
      includeNote: s.includeNote,
    })),
  );

  ngOnInit(): void {
    this.load();
  }

  /** Format a scaled quantity: up to 2 decimals, trailing zeros stripped. */
  private formatQuantity(value: number): string {
    return Number(value.toFixed(2)).toString();
  }

  protected incServings(): void {
    this.selectedServings.update((n) => n + 1);
  }

  protected decServings(): void {
    this.selectedServings.update((n) => Math.max(1, n - 1));
  }

  protected openCookMode(): void {
    this.cookMode.set(true);
  }

  protected closeCookMode(): void {
    this.cookMode.set(false);
  }

  /** Normalize a user-entered source link to an absolute external URL. */
  protected externalHref(url: string): string {
    return /^https?:\/\//i.test(url) ? url : `https://${url}`;
  }

  /** Fixed 1..3 scale used to render the difficulty bars and price symbols. */
  protected readonly levels = [1, 2, 3] as const;

  /** Difficulty as a 1..3 rank (0 when unset) for the bar meter. */
  protected difficultyLevel(): number {
    return { easy: 1, medium: 2, hard: 3 }[this.recipe()?.difficulty ?? ''] ?? 0;
  }

  /** Price as a 1..3 rank (0 when unset) for the € symbols. */
  protected priceLevelValue(): number {
    return { low: 1, medium: 2, high: 3 }[this.recipe()?.priceLevel ?? ''] ?? 0;
  }

  /** A representative emoji for the recipe's course. */
  protected courseEmoji(course: string | undefined): string {
    return (
      {
        aperitif: '🥂',
        starter: '🥗',
        main: '🍽️',
        dessert: '🍰',
        side: '🍚',
        drink: '🍹',
        breakfast: '🥐',
        snack: '🍿',
      }[course ?? ''] ?? '🍴'
    );
  }

  protected openAdd(kind: AddTargetKind): void {
    this.addKind.set(kind);
    this.addOpen.set(true);
  }

  /**
   * Stable per-image blob loaders, keyed by image id. Memoized on the recipe so
   * the `[load]` reference stays identical across unrelated change detections
   * (e.g. the servings scaler) — otherwise `app-auth-image` would re-fetch on
   * every tick.
   */
  private readonly imgLoaders = computed(() => {
    const r = this.recipe();
    const map = new Map<string, () => Observable<Blob>>();
    if (!r?.id) {
      return map;
    }
    const recipeId = r.id;
    for (const img of r.images ?? []) {
      if (img.id) {
        const imageId = img.id;
        map.set(imageId, () => this.recipesApi.downloadRecipeImage(recipeId, imageId));
      }
    }
    return map;
  });

  protected imgLoader(img: RecipesRecipeImage): (() => Observable<Blob>) | null {
    return img.id ? this.imgLoaders().get(img.id) ?? null : null;
  }

  /**
   * Builds an authenticated media URL using the ?token= query param so that
   * <video src> can stream with native Range request support. Reading
   * authService.token() inside a template expression makes this reactive —
   * the URL regenerates automatically when the JWT changes (login / logout).
   */
  protected mediaUrl(recipeId: string, imageId: string): string {
    const token = this.authService.token();
    const path = `/api/v1/user/recipes/${recipeId}/images/${imageId}`;
    return token
      ? `${environment.apiUrl}${path}?token=${encodeURIComponent(token)}`
      : `${environment.apiUrl}${path}`;
  }

  /** Optimistically flip the favorite flag; revert + toast on failure. */
  protected toggleFavorite(): void {
    const r = this.recipe();
    if (!r?.id) {
      return;
    }
    const next = !r.isFavorite;
    this.recipe.set({ ...r, isFavorite: next });
    this.facade.setFavorite(r.id, next).subscribe({
      error: (err: ApiError) => {
        this.recipe.set({ ...r, isFavorite: !next });
        this.error(err);
      },
    });
  }

  protected openShare(): void {
    this.shareOpen.set(true);
    this.loadShares();
  }

  protected doShare(req: ShareRequest): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.sharing.set(true);
    this.sharingApi
      .shareRecipe(id, { email: req.email, permission: req.permission, includeNote: req.includeNote })
      .subscribe({
        next: () => {
          this.sharing.set(false);
          this.toast('share.shared');
          this.loadShares();
        },
        error: (err: ApiError) => {
          this.sharing.set(false);
          this.error(err);
        },
      });
  }

  protected doUnshare(userId: string): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.sharingApi.unshareRecipe(id, userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.loadShares();
      },
      error: (err: ApiError) => this.error(err),
    });
  }


  protected exportPdf(): void {
    const r = this.recipe();
    if (!r?.id || this.exporting()) {
      return;
    }
    this.exporting.set(true);
    this.recipesApi.exportRecipePDF(r.id).subscribe({
      next: (blob) => {
        this.exporting.set(false);
        this.downloadBlob(blob, `${this.slugify(r.title) || 'recipe'}.pdf`);
        this.toast('recipes.exported');
      },
      error: (err: ApiError) => {
        this.exporting.set(false);
        this.error(err);
      },
    });
  }

  private downloadBlob(blob: Blob, fileName: string): void {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  private slugify(value: string | undefined): string {
    return (value ?? '')
      .normalize('NFD')
      .replace(/[̀-ͯ]/g, '')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/(^-|-$)/g, '');
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('recipes.deleteConfirmHeader'),
      message: this.translate.instant('recipes.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => this.doDelete(),
    });
  }

  private doDelete(): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.recipesApi.deleteRecipe(id).subscribe({
      next: () => {
        this.toast('recipes.deleted');
        void this.router.navigate(['/app/recipes']);
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Copy an accessible (shared/family) recipe into the viewer's own book. */
  protected copy(): void {
    const r = this.recipe();
    if (!r?.id || this.copying()) {
      return;
    }
    this.copying.set(true);
    this.recipesApi.copyRecipe(r.id).subscribe({
      next: (copy) => {
        this.copying.set(false);
        this.toast('shared.recipes.copied');
        void this.router.navigate(['/app/recipes', copy.id]);
      },
      error: (err: ApiError) => {
        this.copying.set(false);
        this.error(err);
      },
    });
  }

  private load(): void {
    this.loading.set(true);
    this.recipesApi.getRecipe(this.id()).subscribe({
      next: (r) => {
        this.recipe.set(r);
        this.permission.set(r.permission);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  private loadShares(): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.sharingApi.listRecipeShares(id).subscribe((s) => this.shares.set(s));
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
