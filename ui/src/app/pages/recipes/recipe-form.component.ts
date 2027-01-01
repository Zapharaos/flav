import { ChangeDetectionStrategy, Component, computed, DestroyRef, HostListener, inject, input, OnInit, signal, WritableSignal } from '@angular/core';
import {
  FormArray,
  FormControl,
  FormGroup,
  ReactiveFormsModule,
  Validators,
} from '@angular/forms';
import { FormsModule } from '@angular/forms';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { debounceTime, forkJoin, merge, Observable } from 'rxjs';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { InputText } from 'primeng/inputtext';
import { InputNumber } from 'primeng/inputnumber';
import { Textarea } from 'primeng/textarea';
import { Select } from 'primeng/select';
import { MultiSelect } from 'primeng/multiselect';

import {
  ReferencesService,
  RecipesRecipeImage,
  RecipesRecipeInput,
  RecipesRecipeWithRelations,
  RecipesService,
} from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { keptFormKey, LibraryImageService, LibraryLookupService, UploadLimitsService } from '@core/recipes';
import { IMAGE_MEDIUM } from '@core/images/image-cache.service';
import { FamiliesStore } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { ComboboxComponent } from '@shared/components/combobox/combobox.component';
import { InfoHintComponent } from '@shared/components/info-hint/info-hint.component';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { FormDetailSkeletonComponent } from '@shared/components/form-detail-skeleton/form-detail-skeleton.component';
import { UnsavedChanges } from '@shared/utils/unsaved-changes.guard';
import { VocabOption, VocabService } from '@shared/vocab/vocab.service';
import { RecipeVideoComponent } from './recipe-video.component';

@Component({
  selector: 'app-recipe-form',
  imports: [
    FamilySharesSelectComponent,
    ReactiveFormsModule,
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    InputText,
    InputNumber,
    Textarea,
    Select,
    MultiSelect,
    ComboboxComponent,
    InfoHintComponent,
    AuthImageComponent,
    LibraryThumbComponent,
    RecipeVideoComponent,
    FormDetailSkeletonComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-form.component.html',
  providers: [LibraryLookupService],
})
export class RecipeFormComponent implements OnInit, UnsavedChanges {
  private readonly recipesApi = inject(RecipesService);
  private readonly referencesApi = inject(ReferencesService);
  private readonly libraryLookup = inject(LibraryLookupService);
  private readonly libraryImages = inject(LibraryImageService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  private readonly destroyRef = inject(DestroyRef);
  protected readonly vocab = inject(VocabService);
  protected readonly uploadLimits = inject(UploadLimitsService);
  private readonly authService = inject(AuthService);

  /** Present in edit mode (`/app/recipes/:id/edit`), absent when creating. */
  readonly id = input<string>();

  private readonly families = inject(FamiliesStore);
  /**
   * Explicit family grants, or `null` while the user hasn't touched the selector.
   * On create, `null` omits `familyIds` so the server applies the user's default
   * groups; sending `[]` instead would silently make it private.
   */
  private readonly familyIdsSel = signal<string[] | null>(null);
  /** What the selector shows: the explicit choice, else the default groups. */
  protected readonly familyIdsValue = computed(
    () => this.familyIdsSel() ?? this.families.recipeDefaults(),
  );
  /** False when editing someone else's recipe via an 'edit' grant. */
  private readonly ownsRecipe = signal(true);
  /**
   * Family grants are the owner's call — an edit-permission recipient gets a 403.
   * Hide the selector and omit the field for everyone else.
   */
  protected readonly canShareFamilies = computed(
    () => this.ownsRecipe() && this.families.families().length > 0,
  );
  protected onFamilyIdsChange(ids: string[]): void {
    this.familyIdsSel.set(ids);
  }

  protected readonly saving = signal(false);
  protected readonly importing = signal(false);
  /** Last imported recipe: keeps the values the form does not show, such as the detailed nutrition. */
  private imported: RecipesRecipeInput = {};
  /** Edit mode fetches the recipe first; true until it arrives (always false when creating). */
  protected readonly loading = signal(false);
  protected readonly diets = signal<string[]>([]);
  protected readonly cuisineValue = signal('');
  protected readonly tags = signal<string[]>([]);

  protected readonly cuisineNames = signal<string[]>([]);
  protected readonly tagNames = signal<string[]>([]);
  protected readonly ingredientNames = signal<string[]>([]);
  protected readonly utensilNames = signal<string[]>([]);

  /**
   * Unit select options for one ingredient row. The unit field is free-form, so
   * a stored value outside the canonical list (import, legacy or custom data) is
   * appended as its own option — shown with its raw code — so it stays visible
   * and selected instead of silently clearing.
   */
  protected unitOptionsFor(current: string | null | undefined): VocabOption[] {
    const options = this.vocab.unitOptions();
    if (current && !options.some((o) => o.value === current)) {
      return [...options, { label: this.vocab.unitLabel(current), value: current }];
    }
    return options;
  }

  /**
   * name → library id, to show a thumbnail for known ingredients/utensils. Backed by
   * the shared {@link LibraryLookupService}. Bound to the combobox resolver inputs as
   * stable references.
   */
  protected readonly ingredientIdResolver = this.libraryLookup.idResolver('ingredient');
  protected readonly utensilIdResolver = this.libraryLookup.idResolver('utensil');

  /** Recipe media (images + videos): existing ones in edit mode; staged (uploaded after save) in create mode. */
  protected readonly formImages = signal<RecipesRecipeImage[]>([]);
  protected readonly stagedFiles = signal<{ file: File; url: string; role: string; isVideo: boolean }[]>([]);

  /** Existing media split by kind (edit mode). Videos carry role 'video'. */
  protected readonly formPhotos = computed(() => this.formImages().filter((i) => i.role !== 'video'));
  protected readonly formVideos = computed(() => this.formImages().filter((i) => i.role === 'video'));
  /** Staged media split by kind (create mode). */
  protected readonly stagedPhotos = computed(() => this.stagedFiles().filter((s) => !s.isVideo));
  protected readonly stagedVideos = computed(() => this.stagedFiles().filter((s) => s.isVideo));
  /**
   * Images picked for ingredients that are NOT yet in the shared library, keyed by
   * their row's FormGroup. Kept local (freely replaceable, discarded if the row is
   * removed) and only uploaded after the recipe — and thus the library entries — are
   * saved. Mirrors the {@link stagedFiles} pattern used for recipe images.
   */
  private readonly stagedIngredientImages = signal<Map<FormGroup, { file: File; url: string }>>(
    new Map(),
  );
  /** Same staging mechanism as {@link stagedIngredientImages}, for new utensil rows. */
  private readonly stagedUtensilImages = signal<Map<FormGroup, { file: File; url: string }>>(
    new Map(),
  );
  protected readonly form = new FormGroup({
    title: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
    status: new FormControl('published', { nonNullable: true }),
    course: new FormControl('', { nonNullable: true }),
    difficulty: new FormControl<string | null>(null),
    priceLevel: new FormControl<string | null>(null),
    servings: new FormControl<number | null>(null),
    prepTimeMinutes: new FormControl<number | null>(null),
    cookTimeMinutes: new FormControl<number | null>(null),
    restTimeMinutes: new FormControl<number | null>(null),
    nutriScore: new FormControl<string | null>(null),
    greenScore: new FormControl<string | null>(null),
    caloriesKcal: new FormControl<number | null>(null),
    sourceLink: new FormControl('', { nonNullable: true }),
    note: new FormControl('', { nonNullable: true }),
    ingredients: new FormArray<FormGroup>([]),
    utensils: new FormArray<FormGroup>([]),
    steps: new FormArray<FormGroup>([]),
  });

  get ingredients(): FormArray<FormGroup> {
    return this.form.controls.ingredients;
  }
  get utensils(): FormArray<FormGroup> {
    return this.form.controls.utensils;
  }
  get steps(): FormArray<FormGroup> {
    return this.form.controls.steps;
  }

  /** What the form held when it was loaded or saved, to notice unsaved changes. Empty until then. */
  private saved = '';
  private savedPhotos = '';
  /** The recipe on the server, empty when creating. */
  private base: RecipesRecipeWithRelations = {};
  private keptKey = '';
  /** The unsaved changes are kept in this browser. */
  protected readonly kept = signal(false);
  /** They come from an earlier visit; `changed` when the recipe was saved elsewhere since. */
  protected readonly restored = signal<'same' | 'changed' | null>(null);

  constructor() {
    merge(
      this.form.valueChanges,
      toObservable(computed(() => [this.cuisineValue(), this.tags(), this.diets(), this.familyIdsSel()])),
    )
      .pipe(debounceTime(500), takeUntilDestroyed())
      .subscribe(() => this.keep());
  }

  private discardStaged(): void {
    for (const store of [this.stagedIngredientImages, this.stagedUtensilImages]) {
      for (const img of store().values()) {
        URL.revokeObjectURL(img.url);
      }
      store.set(new Map());
    }
    for (const s of this.stagedFiles()) {
      URL.revokeObjectURL(s.url);
    }
    this.stagedFiles.set([]);
  }

  /** Fills the form from a web page, after a confirmation if that replaces something. Nothing is saved. */
  protected importFrom(url: string): void {
    if (!url.trim() || this.importing()) {
      return;
    }
    if (!this.isDirty()) {
      this.runImport(url);
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('recipes.import.title'),
      message: this.translate.instant('recipes.import.replace'),
      acceptLabel: this.translate.instant('recipes.import.action'),
      rejectLabel: this.translate.instant('common.cancel'),
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      accept: () => this.runImport(url),
    });
  }

  private runImport(url: string): void {
    this.importing.set(true);
    this.recipesApi.importRecipe({ url }).subscribe({
      next: ({ recipe = {}, cover, coverMimeType: type }) => {
        this.importing.set(false);
        this.imported = recipe;
        const families = this.familyIdsSel();
        this.discardStaged();
        this.patchFrom({
          ...recipe,
          status: this.form.controls.status.value,
          cuisine: { name: recipe.cuisine },
          tags: [],
          utensils: [],
          // Never published by the sites: empty strings would hide the placeholders
          difficulty: undefined,
          priceLevel: undefined,
          nutriScore: undefined,
          greenScore: undefined,
        });
        this.familyIdsSel.set(families);
        if (cover && type) {
          const bytes = Uint8Array.from(atob(cover), (c) => c.charCodeAt(0));
          const file = new File([bytes], `cover.${type.split('/')[1]}`, { type });
          this.stagedFiles.set([{ file, url: URL.createObjectURL(file), role: 'cover', isVideo: false }]);
        }
        this.toast('recipes.import.done');
      },
      error: (err: ApiError) => {
        this.importing.set(false);
        this.error(err);
      },
    });
  }

  private content(): string {
    return JSON.stringify({
      form: this.form.getRawValue(),
      cuisine: this.cuisineValue(),
      tags: this.tags(),
      diets: this.diets(),
      familyIds: this.familyIdsSel(),
      imported: this.imported,
    });
  }

  /** The photos waiting for the save: too heavy for the browser storage, they are not kept. */
  private photos(): string {
    return [
      ...this.stagedFiles(),
      ...this.stagedIngredientImages().values(),
      ...this.stagedUtensilImages().values(),
    ]
      .map((s) => s.url)
      .join();
  }

  private markSaved(): void {
    this.saved = this.content();
    this.savedPhotos = this.photos();
    this.restored.set(null);
    this.keep();
  }

  private isDirty(): boolean {
    return !!this.saved && (this.content() !== this.saved || this.photos() !== this.savedPhotos);
  }

  /**
   * Keeps the changes in this browser. Not on the server: the family would see a published
   * recipe half written, and the shared library would fill with names half typed.
   * False when the browser refuses.
   */
  private keep(): boolean {
    if (!this.saved || !this.authService.isAuthenticated()) {
      return true;
    }
    const content = this.content();
    try {
      if (content !== this.saved) {
        localStorage.setItem(this.keptKey, JSON.stringify({ updatedAt: this.base.updatedAt, content }));
        this.kept.set(true);
      } else if (this.kept()) {
        localStorage.removeItem(this.keptKey);
        this.kept.set(false);
      }
      return true;
    } catch {
      this.kept.set(false);
      return false;
    }
  }

  /** Fills the form with the recipe of the server (or nothing), then with the changes kept earlier. */
  private start(base: RecipesRecipeWithRelations): void {
    this.base = base;
    this.reset();
    try {
      const kept = JSON.parse(localStorage.getItem(this.keptKey) ?? 'null');
      if (!kept) {
        return;
      }
      const { form, cuisine, tags, diets, familyIds, imported } = JSON.parse(kept.content);
      this.patchFrom({
        ...base,
        ...form,
        cuisine: { name: cuisine },
        tags: tags.map((name: string) => ({ name })),
        diets,
      });
      this.familyIdsSel.set(familyIds);
      this.imported = imported;
      this.kept.set(true);
      this.restored.set(kept.updatedAt === base.updatedAt ? 'same' : 'changed');
    } catch {
      this.reset(); // unreadable: written by another version of the app
    }
  }

  /** Back to what the server holds. */
  private reset(): void {
    this.discardStaged();
    this.imported = {};
    this.patchFrom(this.base);
    if (!this.id()) {
      this.familyIdsSel.set(null);
    }
    this.markSaved();
  }

  /** Drops the changes, after a confirmation, then leaves the form when asked to. */
  protected discard(leave: boolean): void {
    const done = (): void => {
      if (leave) {
        void this.router.navigate(this.id() ? ['/app/recipes', this.id()] : ['/app/recipes']);
      }
    };
    if (!this.isDirty()) {
      done();
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('recipes.form.discard'),
      message: this.translate.instant('recipes.form.discardMessage'),
      acceptLabel: this.translate.instant('recipes.form.discard'),
      rejectLabel: this.translate.instant('recipes.form.keepEditing'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      accept: () => {
        this.base = { ...this.base, images: this.formImages() }; // those are saved at once
        this.reset();
        done();
      },
    });
  }

  /** Would leaving lose something? */
  hasUnsavedChanges(): boolean {
    if (!this.saved || !this.authService.isAuthenticated()) {
      return false;
    }
    return !this.keep() || this.photos() !== this.savedPhotos;
  }

  unsavedMessage(): string {
    return this.keep() ? 'recipes.form.photosLost' : 'common.unsaved.message';
  }

  /** Same question from the browser, when the tab is closed or reloaded. */
  @HostListener('window:beforeunload', ['$event'])
  protected onBeforeUnload(event: BeforeUnloadEvent): void {
    if (this.hasUnsavedChanges()) {
      event.preventDefault();
    }
  }

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.uploadLimits.load();
    this.destroyRef.onDestroy(() => {
      this.keep();
      this.discardStaged();
    });
    this.loadSuggestions();
    const id = this.id();
    this.keptKey = keptFormKey(this.authService.currentUser()?.id ?? '', id);
    if (id) {
      this.loading.set(true);
      this.recipesApi.getRecipe(id).subscribe({
        next: (r) => {
          this.start(r);
          this.loading.set(false);
        },
        error: () => this.loading.set(false),
      });
    } else {
      this.start({});
    }
  }

  protected addIngredient(): void {
    this.ingredients.push(
      new FormGroup({
        name: new FormControl('', { nonNullable: true }),
        quantity: new FormControl<number | null>(null),
        unit: new FormControl('', { nonNullable: true }),
        note: new FormControl('', { nonNullable: true }),
      }),
    );
  }
  protected removeIngredient(i: number): void {
    this.clearStagedImage(this.stagedIngredientImages, this.ingredients.at(i));
    this.ingredients.removeAt(i);
  }

  /** Staged (not-yet-uploaded) image for a new ingredient row, if any. */
  protected stagedIngredientImage(ing: FormGroup): { url: string } | undefined {
    return this.stagedIngredientImages().get(ing);
  }
  /** Staged (not-yet-uploaded) image for a new utensil row, if any. */
  protected stagedUtensilImage(u: FormGroup): { url: string } | undefined {
    return this.stagedUtensilImages().get(u);
  }

  /** Pick/replace the local image staged for a new ingredient row (no upload yet). */
  protected stageIngredientImage(ing: FormGroup, event: Event, input: HTMLInputElement): void {
    this.stageImage(this.stagedIngredientImages, ing, event, input);
  }
  /** Pick/replace the local image staged for a new utensil row (no upload yet). */
  protected stageUtensilImage(u: FormGroup, event: Event, input: HTMLInputElement): void {
    this.stageImage(this.stagedUtensilImages, u, event, input);
  }

  private stageImage(
    store: WritableSignal<Map<FormGroup, { file: File; url: string }>>,
    group: FormGroup,
    event: Event,
    input: HTMLInputElement,
  ): void {
    const file = (event.target as HTMLInputElement).files?.[0];
    input.value = '';
    if (!file || !file.type.startsWith('image/')) {
      return;
    }
    const next = new Map(store());
    const prev = next.get(group);
    if (prev) {
      URL.revokeObjectURL(prev.url);
    }
    next.set(group, { file, url: URL.createObjectURL(file) });
    store.set(next);
  }

  private clearStagedImage(
    store: WritableSignal<Map<FormGroup, { file: File; url: string }>>,
    group: FormGroup,
  ): void {
    const map = store();
    const prev = map.get(group);
    if (!prev) {
      return;
    }
    URL.revokeObjectURL(prev.url);
    const next = new Map(map);
    next.delete(group);
    store.set(next);
  }

  // ── Ingredient drag-and-drop reordering (native HTML5 DnD) ────────────────
  protected readonly dragIngredientIndex = signal<number | null>(null);
  protected readonly dragOverIngredientIndex = signal<number | null>(null);

  protected onIngredientDragStart(event: DragEvent, index: number): void {
    this.dragIngredientIndex.set(index);
    // Firefox refuses to start a drag unless data is set; 'move' hides the copy cursor.
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', String(index));
    }
  }
  protected onIngredientDragOver(event: DragEvent, index: number): void {
    event.preventDefault();
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move';
    }
    this.dragOverIngredientIndex.set(index);
  }
  protected onIngredientDrop(event: DragEvent, index: number): void {
    // Stop the browser's default drop (e.g. inserting the dragged text into an input).
    event.preventDefault();
    const from = this.dragIngredientIndex();
    this.dragIngredientIndex.set(null);
    this.dragOverIngredientIndex.set(null);
    if (from === null || from === index) {
      return;
    }
    const control = this.ingredients.at(from);
    this.ingredients.removeAt(from);
    this.ingredients.insert(index, control);
  }
  protected onIngredientDragEnd(): void {
    this.dragIngredientIndex.set(null);
    this.dragOverIngredientIndex.set(null);
  }

  // ── Utensils (editable rows: name + optional note, same pattern as ingredients) ──
  protected addUtensil(): void {
    this.utensils.push(
      new FormGroup({
        name: new FormControl('', { nonNullable: true }),
        note: new FormControl('', { nonNullable: true }),
      }),
    );
  }
  protected removeUtensil(i: number): void {
    this.clearStagedImage(this.stagedUtensilImages, this.utensils.at(i));
    this.utensils.removeAt(i);
  }

  // ── Utensil drag-and-drop reordering (native HTML5 DnD) ───────────────────
  protected readonly dragUtensilIndex = signal<number | null>(null);
  protected readonly dragOverUtensilIndex = signal<number | null>(null);

  protected onUtensilDragStart(event: DragEvent, index: number): void {
    this.dragUtensilIndex.set(index);
    // Firefox refuses to start a drag unless data is set; 'move' hides the copy cursor.
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', String(index));
    }
  }
  protected onUtensilDragOver(event: DragEvent, index: number): void {
    event.preventDefault();
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move';
    }
    this.dragOverUtensilIndex.set(index);
  }
  protected onUtensilDrop(event: DragEvent, index: number): void {
    // Stop the browser's default drop (e.g. inserting the dragged text into an input).
    event.preventDefault();
    const from = this.dragUtensilIndex();
    this.dragUtensilIndex.set(null);
    this.dragOverUtensilIndex.set(null);
    if (from === null || from === index) {
      return;
    }
    const control = this.utensils.at(from);
    this.utensils.removeAt(from);
    this.utensils.insert(index, control);
  }
  protected onUtensilDragEnd(): void {
    this.dragUtensilIndex.set(null);
    this.dragOverUtensilIndex.set(null);
  }

  protected addStep(): void {
    this.steps.push(
      new FormGroup({
        title: new FormControl('', { nonNullable: true }),
        instruction: new FormControl('', { nonNullable: true }),
        durationMinutes: new FormControl<number | null>(null),
      }),
    );
  }
  protected removeStep(i: number): void {
    this.steps.removeAt(i);
  }

  // ── Step drag-and-drop reordering (native HTML5 DnD) ──────────────────────
  protected readonly dragStepIndex = signal<number | null>(null);
  protected readonly dragOverStepIndex = signal<number | null>(null);

  protected onStepDragStart(event: DragEvent, index: number): void {
    this.dragStepIndex.set(index);
    // Firefox refuses to start a drag unless data is set; 'move' hides the copy cursor.
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', String(index));
    }
  }

  protected onStepDragOver(event: DragEvent, index: number): void {
    event.preventDefault();
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move';
    }
    this.dragOverStepIndex.set(index);
  }

  protected onStepDrop(event: DragEvent, index: number): void {
    // Stop the browser's default drop (e.g. inserting the dragged text into the textarea).
    event.preventDefault();
    const from = this.dragStepIndex();
    this.dragStepIndex.set(null);
    this.dragOverStepIndex.set(null);
    if (from === null || from === index) {
      return;
    }
    const control = this.steps.at(from);
    this.steps.removeAt(from);
    this.steps.insert(index, control);
  }

  protected onStepDragEnd(): void {
    this.dragStepIndex.set(null);
    this.dragOverStepIndex.set(null);
  }

  // ── Recipe images ─────────────────────────────────────────────────────────
  /**
   * Stable loader reference per image id. `app-auth-image` re-fetches whenever
   * its `load` input changes reference, so returning a fresh closure on every
   * change-detection pass would make the thumbnail flash/reload endlessly.
   */
  private readonly imageLoaders = new Map<string, () => Observable<Blob>>();

  protected imageLoader(img: RecipesRecipeImage): (() => Observable<Blob>) | null {
    const recipeId = this.id();
    if (!recipeId || !img.id) {
      return null;
    }
    const imageId = img.id;
    let loader = this.imageLoaders.get(imageId);
    if (!loader) {
      loader = (): Observable<Blob> => this.recipesApi.downloadRecipeImage(recipeId, imageId, IMAGE_MEDIUM);
      this.imageLoaders.set(imageId, loader);
    }
    return loader;
  }

  protected readonly dragOverImages = signal(false);

  protected onImagesDragOver(event: DragEvent): void {
    event.preventDefault();
    this.dragOverImages.set(true);
  }
  protected onImagesDragLeave(): void {
    this.dragOverImages.set(false);
  }
  protected onImagesDrop(event: DragEvent): void {
    event.preventDefault();
    this.dragOverImages.set(false);
    this.addFiles(event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : []);
  }

  protected onImageSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    this.addFiles(input.files ? Array.from(input.files) : []);
    input.value = '';
  }

  /**
   * Classify a picked file as image or video. Falls back to the file extension when
   * the OS reports an empty MIME type (common on Windows), so real videos aren't dropped.
   */
  private classify(file: File): 'image' | 'video' | null {
    const t = file.type;
    if (t.startsWith('image/')) {
      return 'image';
    }
    if (t.startsWith('video/')) {
      return 'video';
    }
    const ext = file.name.split('.').pop()?.toLowerCase() ?? '';
    if (['jpg', 'jpeg', 'png', 'webp', 'gif', 'avif', 'bmp', 'svg'].includes(ext)) {
      return 'image';
    }
    if (['mp4', 'webm', 'mov', 'm4v', 'ogv', 'ogg'].includes(ext)) {
      return 'video';
    }
    return null;
  }

  /**
   * Upload (edit mode) or stage (create mode) the given media files. Images get role
   * `gallery`; videos get role `video` after passing the size / MIME / count limits.
   */
  private addFiles(files: File[]): void {
    const recipeId = this.id();
    const maxVideos = this.uploadLimits.limits()?.maxVideosPerRecipe ?? 0;
    const maxVideoBytes = this.uploadLimits.maxVideoBytes();
    let videoCount = recipeId ? this.formVideos().length : this.stagedVideos().length;

    const accepted: { file: File; isVideo: boolean }[] = [];
    for (const file of files) {
      const kind = this.classify(file);
      if (!kind) {
        continue;
      }
      if (kind === 'video') {
        if (maxVideoBytes !== Infinity && file.size > maxVideoBytes) {
          this.warn('recipes.images.videos.errorSize', { max: this.uploadLimits.limits()?.maxVideoSizeMB });
          continue;
        }
        if (!this.uploadLimits.isVideoMimeAllowed(file.type)) {
          this.warn('recipes.images.videos.errorMime');
          continue;
        }
        if (maxVideos > 0 && videoCount >= maxVideos) {
          this.warn('recipes.images.videos.errorCount');
          continue;
        }
        videoCount++;
      }
      accepted.push({ file, isVideo: kind === 'video' });
    }
    if (!accepted.length) {
      return;
    }

    if (recipeId) {
      forkJoin(
        accepted.map((a) =>
          this.recipesApi.uploadRecipeImage(recipeId, a.file, a.isVideo ? 'video' : 'gallery'),
        ),
      ).subscribe({
        next: () => {
          this.toast('recipes.images.uploaded');
          this.loadImages();
        },
        error: (err: ApiError) => this.error(err),
      });
    } else {
      this.stagedFiles.set([
        ...this.stagedFiles(),
        ...accepted.map((a) => ({
          file: a.file,
          url: URL.createObjectURL(a.file),
          role: a.isVideo ? 'video' : 'gallery',
          isVideo: a.isVideo,
        })),
      ]);
    }
  }

  /** Promote an existing image to the single cover, demoting the previous one (edit mode). */
  protected setCover(img: RecipesRecipeImage): void {
    const recipeId = this.id();
    if (!recipeId || !img.id || img.role === 'cover') {
      return;
    }
    const ops: Observable<unknown>[] = [];
    const current = this.formImages().find((i) => i.role === 'cover' && i.id !== img.id);
    if (current?.id) {
      ops.push(this.recipesApi.patchRecipeImage(recipeId, current.id, { role: 'gallery' }));
    }
    ops.push(this.recipesApi.patchRecipeImage(recipeId, img.id, { role: 'cover' }));
    forkJoin(ops).subscribe({
      next: () => this.loadImages(),
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Promote a staged file to the single cover, demoting any previous cover (create mode). */
  protected setStagedCover(staged: { url: string }): void {
    this.stagedFiles.set(
      this.stagedFiles().map((s) => ({
        ...s,
        role: s.url === staged.url ? 'cover' : s.role === 'cover' ? 'gallery' : s.role,
      })),
    );
  }

  protected deleteImage(img: RecipesRecipeImage): void {
    const recipeId = this.id();
    if (!recipeId || !img.id) {
      return;
    }
    this.recipesApi.deleteRecipeImage(recipeId, img.id).subscribe({
      next: () => this.loadImages(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected removeStaged(staged: { url: string }): void {
    URL.revokeObjectURL(staged.url);
    this.stagedFiles.set(this.stagedFiles().filter((s) => s.url !== staged.url));
  }

  // ── Existing-image reordering (edit mode, native HTML5 DnD) ───────────────
  // Keyed by image id; drop persists the new order by patching each image's position.
  protected readonly dragImageId = signal<string | null>(null);
  protected readonly dragOverImageId = signal<string | null>(null);

  protected onImageDragStart(event: DragEvent, img: RecipesRecipeImage): void {
    this.dragImageId.set(img.id ?? null);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      // Firefox refuses to start a drag unless data is set on the transfer.
      event.dataTransfer.setData('text/plain', img.id ?? '');
    }
  }
  protected onImageDragOver(event: DragEvent, img: RecipesRecipeImage): void {
    event.preventDefault();
    event.stopPropagation(); // keep the file-drop zone from reacting to a card drag
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move';
    }
    this.dragOverImageId.set(img.id ?? null);
  }
  protected onImageDrop(event: DragEvent, target: RecipesRecipeImage): void {
    event.preventDefault();
    event.stopPropagation();
    const fromId = this.dragImageId();
    this.dragImageId.set(null);
    this.dragOverImageId.set(null);
    const recipeId = this.id();
    if (!recipeId || !fromId || !target.id || fromId === target.id) {
      return;
    }
    const list = [...this.formImages()];
    const from = list.findIndex((i) => i.id === fromId);
    const to = list.findIndex((i) => i.id === target.id);
    if (from < 0 || to < 0) {
      return;
    }
    const [moved] = list.splice(from, 1);
    list.splice(to, 0, moved);
    this.formImages.set(list); // optimistic; reload reconciles with the server
    forkJoin(
      list.map((img, idx) => this.recipesApi.patchRecipeImage(recipeId, img.id!, { position: idx })),
    ).subscribe({
      next: () => this.loadImages(),
      error: (err: ApiError) => {
        this.error(err);
        this.loadImages();
      },
    });
  }
  protected onImageDragEnd(): void {
    this.dragImageId.set(null);
    this.dragOverImageId.set(null);
  }

  // ── Staged-image reordering (create mode, native HTML5 DnD) ───────────────
  // Keyed by blob url; drop reorders the local array (uploaded, in order, after save).
  protected readonly dragStagedUrl = signal<string | null>(null);
  protected readonly dragOverStagedUrl = signal<string | null>(null);

  protected onStagedDragStart(event: DragEvent, staged: { url: string }): void {
    this.dragStagedUrl.set(staged.url);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', staged.url);
    }
  }
  protected onStagedDragOver(event: DragEvent, staged: { url: string }): void {
    event.preventDefault();
    event.stopPropagation();
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move';
    }
    this.dragOverStagedUrl.set(staged.url);
  }
  protected onStagedDrop(event: DragEvent, target: { url: string }): void {
    event.preventDefault();
    event.stopPropagation();
    const fromUrl = this.dragStagedUrl();
    this.dragStagedUrl.set(null);
    this.dragOverStagedUrl.set(null);
    if (!fromUrl || fromUrl === target.url) {
      return;
    }
    const list = [...this.stagedFiles()];
    const from = list.findIndex((s) => s.url === fromUrl);
    const to = list.findIndex((s) => s.url === target.url);
    if (from < 0 || to < 0) {
      return;
    }
    const [moved] = list.splice(from, 1);
    list.splice(to, 0, moved);
    this.stagedFiles.set(list);
  }
  protected onStagedDragEnd(): void {
    this.dragStagedUrl.set(null);
    this.dragOverStagedUrl.set(null);
  }

  private loadImages(): void {
    const recipeId = this.id();
    if (!recipeId) {
      return;
    }
    this.recipesApi.listRecipeImages(recipeId).subscribe((imgs) => this.formImages.set(imgs));
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    this.saving.set(true);
    this.keep();
    const payload = this.buildPayload();
    const id = this.id();
    const req = id ? this.recipesApi.patchRecipe(id, payload) : this.recipesApi.createRecipe(payload);
    req.subscribe({
      next: (r) => {
        const recipeId = r.id;
        const finish = (): void => {
          this.saving.set(false);
          this.toast(id ? 'recipes.updated' : 'recipes.created');
          this.markSaved();
          // Replaced, so that Back does not return to the form.
          void this.router.navigate(['/app/recipes', r.id], { replaceUrl: true });
        };
        // Post-save uploads: staged recipe images (create only) and staged library
        // images for newly-named ingredients (both modes) — the entries now exist.
        const uploads: Observable<unknown>[] = [];
        if (!id && recipeId) {
          for (const s of this.stagedFiles()) {
            uploads.push(this.recipesApi.uploadRecipeImage(recipeId, s.file, s.role));
          }
        }
        for (const [group, img] of this.stagedIngredientImages()) {
          const name = (group.get('name')?.value as string)?.trim();
          if (name) {
            uploads.push(this.libraryImages.addImageByName('ingredient', name, img.file));
          }
        }
        for (const [group, img] of this.stagedUtensilImages()) {
          const name = (group.get('name')?.value as string)?.trim();
          if (name) {
            uploads.push(this.libraryImages.addImageByName('utensil', name, img.file));
          }
        }
        if (uploads.length) {
          forkJoin(uploads).subscribe({ next: finish, error: finish });
        } else {
          finish();
        }
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  private buildPayload(): RecipesRecipeInput {
    const v = this.form.getRawValue();
    const clean = (s: string | null): string | undefined => (s && s.trim() ? s.trim() : undefined);
    return {
      ...this.imported,
      title: v.title.trim(),
      description: clean(v.description),
      status: v.status || undefined,
      course: (v.course || undefined) as RecipesRecipeInput.CourseEnum | undefined,
      difficulty: clean(v.difficulty),
      priceLevel: clean(v.priceLevel),
      servings: v.servings ?? undefined,
      prepTimeMinutes: v.prepTimeMinutes ?? undefined,
      cookTimeMinutes: v.cookTimeMinutes ?? undefined,
      restTimeMinutes: v.restTimeMinutes ?? undefined,
      nutriScore: clean(v.nutriScore),
      greenScore: clean(v.greenScore),
      caloriesKcal: v.caloriesKcal ?? undefined,
      cuisine: this.cuisineValue().trim() || undefined,
      sourceLink: clean(v.sourceLink),
      note: clean(v.note),
      // Omitted for non-owners: the backend 403s, and [] would revoke every grant.
      ...(this.canShareFamilies() && this.familyIdsSel() !== null
        ? { familyIds: this.familyIdsSel()! }
        : {}),
      diets: this.diets() as RecipesRecipeInput.DietsEnum[],
      tags: this.tags(),
      utensils: this.utensils.getRawValue()
        .filter((u) => (u['name'] as string)?.trim())
        .map((u) => ({
          name: (u['name'] as string).trim(),
          note: (u['note'] as string) || undefined,
        })),
      ingredients: this.ingredients.getRawValue()
        .filter((i) => (i['name'] as string)?.trim())
        .map((i) => ({
          name: (i['name'] as string).trim(),
          quantity: (i['quantity'] as number | null) ?? undefined,
          unit: (i['unit'] as string) || undefined,
          note: (i['note'] as string) || undefined,
        })),
      steps: this.steps.getRawValue()
        .filter((s) => (s['instruction'] as string)?.trim() || (s['title'] as string)?.trim())
        .map((s) => ({
          title: (s['title'] as string) || undefined,
          instruction: (s['instruction'] as string) || undefined,
          durationMinutes: (s['durationMinutes'] as number | null) ?? undefined,
        })),
    };
  }

  private patchFrom(r: RecipesRecipeWithRelations): void {
    this.form.patchValue({
      title: r.title ?? '',
      description: r.description ?? '',
      status: r.status ?? 'published',
      course: r.course ?? '',
      difficulty: r.difficulty ?? null,
      priceLevel: r.priceLevel ?? null,
      servings: r.servings ?? null,
      prepTimeMinutes: r.prepTimeMinutes ?? null,
      cookTimeMinutes: r.cookTimeMinutes ?? null,
      restTimeMinutes: r.restTimeMinutes ?? null,
      nutriScore: r.nutriScore ?? null,
      greenScore: r.greenScore ?? null,
      caloriesKcal: r.caloriesKcal ?? null,
      sourceLink: r.sourceLink ?? '',
      note: r.note ?? '',
    });
    this.ownsRecipe.set((r.source ?? 'mine') === 'mine');
    this.familyIdsSel.set(r.familyIds ?? []);
    this.cuisineValue.set(r.cuisine?.name ?? '');
    this.formImages.set(r.images ?? []);
    this.diets.set([...(r.diets ?? [])]);
    this.tags.set((r.tags ?? []).map((t) => t.name ?? '').filter(Boolean));
    this.utensils.clear();
    for (const u of [...(r.utensils ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0))) {
      this.utensils.push(
        new FormGroup({
          name: new FormControl(u.name ?? '', { nonNullable: true }),
          note: new FormControl(u.note ?? '', { nonNullable: true }),
        }),
      );
    }
    this.ingredients.clear();
    for (const ing of r.ingredients ?? []) {
      this.ingredients.push(
        new FormGroup({
          name: new FormControl(ing.name ?? '', { nonNullable: true }),
          quantity: new FormControl<number | null>(ing.quantity ?? null),
          unit: new FormControl(ing.unit ?? '', { nonNullable: true }),
          note: new FormControl(ing.note ?? '', { nonNullable: true }),
        }),
      );
    }
    if (this.ingredients.length === 0) {
      this.addIngredient();
    }
    this.steps.clear();
    for (const st of (r.steps ?? []).sort((a, b) => (a.position ?? 0) - (b.position ?? 0))) {
      this.steps.push(
        new FormGroup({
          title: new FormControl(st.title ?? '', { nonNullable: true }),
          instruction: new FormControl(st.instruction ?? '', { nonNullable: true }),
          durationMinutes: new FormControl<number | null>(st.durationMinutes ?? null),
        }),
      );
    }
    if (this.steps.length === 0) {
      this.addStep();
    }
  }

  private loadSuggestions(): void {
    // Autocomplete uses the family-wide vocabulary so a relative's cuisine/tag is
    // suggestable; names still resolve/create in the user's own namespace on save.
    this.referencesApi.listReferences('cuisine', 'family').subscribe((refs) =>
      this.cuisineNames.set(refs.map((r) => r.name ?? '').filter(Boolean)),
    );
    this.referencesApi.listReferences('tag', 'family').subscribe((refs) =>
      this.tagNames.set(refs.map((r) => r.name ?? '').filter(Boolean)),
    );
    this.libraryLookup.refresh('ingredient').subscribe((list) => {
      this.ingredientNames.set(list.map((i) => i.name ?? '').filter(Boolean));
    });
    this.libraryLookup.refresh('utensil').subscribe((list) => {
      this.utensilNames.set(list.map((u) => u.name ?? '').filter(Boolean));
    });
  }

  protected ingredientIdByName(name: string | null | undefined): string | undefined {
    return this.libraryLookup.idByName('ingredient', name);
  }
  protected utensilIdByName(name: string | null | undefined): string | undefined {
    return this.libraryLookup.idByName('utensil', name);
  }

  private toast(key: string): void {
    this.messages.add({
      severity: 'success',
      summary: this.translate.instant('toast.success'),
      detail: this.translate.instant(key),
    });
  }
  private warn(key: string, params?: Record<string, unknown>): void {
    this.messages.add({
      severity: 'warn',
      summary: this.translate.instant('toast.error'),
      detail: this.translate.instant(key, params),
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
