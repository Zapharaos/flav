import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { DatePipe } from '@angular/common';
import { RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Observable } from 'rxjs';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';

import {
  RecipesRecipeImage,
  RecipesRecipeIngredient,
  RecipesRecipeWithRelations,
  RecipesService,
  RecipesVersionRef,
  WishesService,
} from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { IMAGE_MEDIUM } from '@core/images/image-cache.service';
import { environment } from '@environments/environment';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { ShareEntry } from '@shared/components/share-dialog/share-types';
import { ShareSummaryComponent } from '@shared/components/share-summary/share-summary.component';
import { VocabService } from '@shared/vocab/vocab.service';
import { LanguageService } from '@core/i18n/language.service';
import { RecipeCoverComponent } from './recipe-cover.component';
import { LightboxSlide, RecipeLightboxComponent } from './recipe-lightbox.component';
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

/**
 * Presentational recipe view. Renders the full recipe layout (hero, badges,
 * scalable ingredients, steps, collapsible times/nutrition, gallery, note) and
 * owns the purely-local UI state (servings scaler, collapsibles, cook mode, the
 * add-to-plan/list dialog).
 *
 * It carries no data-fetching or side-effecting logic: the owning container
 * loads the recipe and reacts to the action outputs. Pass {@link readonly} to
 * hide every action affordance (e.g. the shared preview page).
 */
@Component({
  selector: 'app-recipe-view',
  imports: [
    DatePipe,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    AuthImageComponent,
    LibraryThumbComponent,
    UserAvatarComponent,
    CardMenuComponent,
    ShareSummaryComponent,
    RecipeCoverComponent,
    RecipeLightboxComponent,
    RecipeCookModeComponent,
    RecipeAddTargetDialogComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-view.component.html',
})
export class RecipeViewComponent {
  private readonly recipesApi = inject(RecipesService);
  private readonly wishesApi = inject(WishesService);
  private readonly authService = inject(AuthService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  protected readonly vocab = inject(VocabService);
  protected readonly language = inject(LanguageService);

  readonly recipe = input.required<RecipesRecipeWithRelations>();
  /** The recipe this one is a version of, when the viewer can open it. */
  readonly original = input<RecipesVersionRef>();
  /** Versions other people (or the viewer) made of this recipe. */
  readonly versions = input<RecipesVersionRef[]>([]);
  /** Hide every action affordance and interactive control that mutates state. */
  readonly readonly = input(false);
  /** The viewer owns the recipe (drives delete/share/favorite visibility). */
  readonly owns = input(false);
  /** The viewer may edit the recipe (drives the edit button). */
  readonly mayEdit = input(false);
  /** Container-driven button loading state for the copy action. */
  readonly copying = input(false);

  readonly favorite = output<void>();
  readonly share = output<void>();

  /** Grants feeding the header's access summary. Owner reads only. */
  readonly shareFamilyIds = input<string[]>([]);
  readonly shareEntries = input<ShareEntry[]>([]);
  readonly delete = output<void>();
  readonly copy = output<void>();
  readonly edit = output<void>();

  /**
   * Overflow menu behind the ellipsis trigger: edit (when permitted), share (owner only), duplicate
   * (always — copies any accessible recipe into the viewer's own book), delete
   * (owner only). Depends on the active language so labels re-translate on switch.
   */
  protected readonly menuItems = computed<CardMenuItem[]>(() => this.buildMenu());

  /** On mobile, the actions without a button of their own come first in the menu. */
  protected readonly mobileMenuItems = computed<CardMenuItem[]>(() => [
    {
      label: this.translate.instant('recipes.addToWishes'),
      icon: 'pi-heart',
      action: () => this.addWish(),
    },
    {
      label: this.translate.instant('recipes.export'),
      icon: 'pi-print',
      action: () => this.exportPdf(),
    },
    ...(this.readonly() ? [] : this.menuItems()),
  ]);

  private buildMenu(): CardMenuItem[] {
    this.language.current();
    const items: CardMenuItem[] = [];
    if (this.mayEdit()) {
      items.push({
        label: this.translate.instant('common.edit'),
        icon: 'pi-pencil',
        action: () => this.edit.emit(),
      });
    }
    if (this.owns()) {
      items.push({
        label: this.translate.instant('share.title'),
        icon: 'pi-share-ios',
        action: () => this.share.emit(),
      });
    }
    items.push({
      label: this.translate.instant(this.owns() ? 'recipes.duplicate' : 'recipes.version.make'),
      icon: 'pi-copy',
      action: () => this.copy.emit(),
    });
    if (this.owns()) {
      items.push({
        label: this.translate.instant('common.delete'),
        icon: 'pi-trash',
        action: () => this.delete.emit(),
        danger: true,
        separatorBefore: true,
      });
    }
    return items;
  }

  /** Local loading state for the self-contained PDF export. */
  protected readonly exporting = signal(false);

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

  /** Everything the full-screen viewer goes through: the main image, the others, the videos. */
  protected readonly slides = computed<LightboxSlide[]>(() => {
    const recipeId = this.recipe().id;
    const media = (this.recipe().images ?? []).filter((m) => m.id);
    if (!recipeId) {
      return [];
    }
    const photos = media.filter((m) => m.role !== 'video');
    const main = photos.find((m) => m.role === 'cover') ?? photos[0];
    return [
      ...(main ? [main] : []),
      ...photos.filter((m) => m !== main),
      ...media.filter((m) => m.role === 'video'),
    ].map((m) =>
      m.role === 'video'
        ? { id: m.id!, videoUrl: this.mediaUrl(recipeId, m.id!) }
        : { id: m.id!, load: () => this.recipesApi.downloadRecipeImage(recipeId, m.id!) },
    );
  });
  /** First slide of the open viewer; null when it is closed. */
  protected readonly lightboxStart = signal<number | null>(null);

  protected openMedia(image: RecipesRecipeImage): void {
    this.lightboxStart.set(this.slides().findIndex((s) => s.id === image.id));
  }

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

  /** The official colors of the Nutri-Score and Green-Score grades. */
  protected gradeClass(grade: string): string {
    return (
      {
        a: 'bg-[#038141] text-white',
        b: 'bg-[#85BB2F] text-black',
        c: 'bg-[#FECB02] text-black',
        d: 'bg-[#EE8100] text-black',
        e: 'bg-[#E63E11] text-black',
      }[grade.toLowerCase()] ?? 'bg-surface-200 dark:bg-surface-700'
    );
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

  protected readonly wishing = signal(false);

  /** Add the recipe to the viewer's wishes, shared with their families like any new wish. */
  protected addWish(): void {
    const id = this.recipe().id;
    if (!id || this.wishing()) {
      return;
    }
    this.wishing.set(true);
    this.wishesApi.createWish({ recipeId: id }).subscribe({
      next: () => {
        this.wishing.set(false);
        this.toast('wishes.added');
      },
      error: (err: ApiError) => {
        this.wishing.set(false);
        this.error(err);
      },
    });
  }

  /** Export the recipe as a PDF and trigger a browser download. Self-contained. */
  protected exportPdf(): void {
    const r = this.recipe();
    if (!r?.id || this.exporting()) {
      return;
    }
    this.exporting.set(true);
    this.recipesApi.exportRecipePDF(r.id, this.language.current()).subscribe({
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
        map.set(imageId, () => this.recipesApi.downloadRecipeImage(recipeId, imageId, IMAGE_MEDIUM));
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
}
