import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import {
  FormArray,
  FormControl,
  FormGroup,
  ReactiveFormsModule,
  Validators,
} from '@angular/forms';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { forkJoin, Observable } from 'rxjs';
import { MessageService } from 'primeng/api';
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
import { ApiError } from '@core/auth';
import { LibraryImageService, LibraryLookupService } from '@core/recipes';
import { apiErrorMessage } from '@core/i18n/error-message';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { ComboboxComponent } from '@shared/components/combobox/combobox.component';
import { InfoHintComponent } from '@shared/components/info-hint/info-hint.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { VocabOption, VocabService } from '@shared/vocab/vocab.service';

@Component({
  selector: 'app-recipe-form',
  imports: [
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
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-form.component.html',
  providers: [LibraryLookupService],
})
export class RecipeFormComponent implements OnInit {
  private readonly recipesApi = inject(RecipesService);
  private readonly referencesApi = inject(ReferencesService);
  private readonly libraryLookup = inject(LibraryLookupService);
  private readonly libraryImages = inject(LibraryImageService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  protected readonly vocab = inject(VocabService);

  /** Present in edit mode (`/app/recipes/:id/edit`), absent when creating. */
  readonly id = input<string>();

  protected readonly saving = signal(false);
  protected diets: string[] = [];
  protected readonly cuisineValue = signal('');
  protected readonly categories = signal<string[]>([]);
  protected readonly tags = signal<string[]>([]);
  protected readonly utensils = signal<string[]>([]);

  protected readonly cuisineNames = signal<string[]>([]);
  protected readonly categoryNames = signal<string[]>([]);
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

  /** Recipe images: existing ones in edit mode; staged (uploaded after save) in create mode. */
  protected readonly formImages = signal<RecipesRecipeImage[]>([]);
  protected readonly stagedFiles = signal<{ file: File; url: string; role: string }[]>([]);
  protected uploadRole = 'gallery';
  protected readonly imageRoleOptions = computed(() =>
    (['cover', 'gallery'] as const).map((value) => ({
      label: this.vocab.label('recipes.images.role.', value),
      value,
    })),
  );

  protected readonly form = new FormGroup({
    title: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
    status: new FormControl('draft', { nonNullable: true }),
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
    steps: new FormArray<FormGroup>([]),
  });

  get ingredients(): FormArray<FormGroup> {
    return this.form.controls.ingredients;
  }
  get steps(): FormArray<FormGroup> {
    return this.form.controls.steps;
  }

  ngOnInit(): void {
    this.loadSuggestions();
    const id = this.id();
    if (id) {
      this.recipesApi.getRecipe(id).subscribe((r) => this.patchFrom(r));
    } else {
      this.addIngredient();
      this.addStep();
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
    this.ingredients.removeAt(i);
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
      loader = (): Observable<Blob> => this.recipesApi.downloadRecipeImage(recipeId, imageId);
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

  /** Upload (edit mode) or stage (create mode) the given image files. */
  private addFiles(files: File[]): void {
    const images = files.filter((f) => f.type.startsWith('image/'));
    if (!images.length) {
      return;
    }
    const recipeId = this.id();
    if (recipeId) {
      forkJoin(
        images.map((f) => this.recipesApi.uploadRecipeImage(recipeId, f, this.uploadRole)),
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
        ...images.map((f) => ({ file: f, url: URL.createObjectURL(f), role: this.uploadRole })),
      ]);
    }
  }

  /** Promote a staged file to cover, demoting any previous cover (create mode). */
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
    const payload = this.buildPayload();
    const id = this.id();
    const req = id ? this.recipesApi.patchRecipe(id, payload) : this.recipesApi.createRecipe(payload);
    req.subscribe({
      next: (r) => {
        const staged = id ? [] : this.stagedFiles();
        const finish = (): void => {
          this.saving.set(false);
          this.toast(id ? 'recipes.updated' : 'recipes.created');
          void this.router.navigate(['/app/recipes', r.id]);
        };
        // On create, upload any staged images to the freshly created recipe first.
        if (staged.length && r.id) {
          const recipeId = r.id;
          forkJoin(
            staged.map((s) => this.recipesApi.uploadRecipeImage(recipeId, s.file, s.role)),
          ).subscribe({ next: finish, error: finish });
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
      diets: this.diets as RecipesRecipeInput.DietsEnum[],
      categories: this.categories(),
      tags: this.tags(),
      utensils: this.utensils(),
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
      status: r.status ?? 'draft',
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
    this.cuisineValue.set(r.cuisine?.name ?? '');
    this.formImages.set(r.images ?? []);
    this.diets = [...(r.diets ?? [])];
    this.categories.set((r.categories ?? []).map((c) => c.name ?? '').filter(Boolean));
    this.tags.set((r.tags ?? []).map((t) => t.name ?? '').filter(Boolean));
    this.utensils.set((r.utensils ?? []).map((u) => u.name ?? '').filter(Boolean));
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
    this.referencesApi.listReferences('cuisine').subscribe((refs) =>
      this.cuisineNames.set(refs.map((r) => r.name ?? '').filter(Boolean)),
    );
    this.referencesApi.listReferences('category').subscribe((refs) =>
      this.categoryNames.set(refs.map((r) => r.name ?? '').filter(Boolean)),
    );
    this.referencesApi.listReferences('tag').subscribe((refs) =>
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

  /**
   * Attach an image to the shared library entry named in an ingredient/utensil row.
   * Resolves (or creates) the entry, then uploads. Any user may add a first image;
   * replacing an existing one is admin-only and returns 403 (surfaced as a toast).
   */
  protected attachLibraryImage(
    kind: 'ingredient' | 'utensil',
    name: string | null | undefined,
    event: Event,
    input: HTMLInputElement,
  ): void {
    const file = (event.target as HTMLInputElement).files?.[0];
    input.value = '';
    const trimmed = (name ?? '').trim();
    if (!file || !trimmed) {
      return;
    }
    const knownId = this.libraryLookup.idByName(kind, trimmed);
    this.libraryImages.addImageByName(kind, trimmed, file, knownId).subscribe({
      next: () => {
        this.toast('recipes.form.imageAttached');
        this.libraryLookup.refresh(kind).subscribe();
      },
      error: (err: ApiError) => this.error(err),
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
