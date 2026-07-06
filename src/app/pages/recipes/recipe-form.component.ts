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
  IngredientsService,
  ReferencesService,
  RecipesRecipeImage,
  RecipesRecipeInput,
  RecipesRecipeWithRelations,
  RecipesService,
  UtensilsService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { ComboboxComponent } from '@shared/components/combobox/combobox.component';
import { InfoHintComponent } from '@shared/components/info-hint/info-hint.component';
import { VocabService } from '@shared/vocab/vocab.service';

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
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <form [formGroup]="form" (ngSubmit)="submit()" class="flex flex-col gap-6 max-w-3xl">
      <a
        [routerLink]="id() ? ['/app/recipes', id()] : ['/app/recipes']"
        class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
        <i class="pi pi-arrow-left text-xs"></i>{{ 'common.back' | translate }}
      </a>

      <h1 class="text-xl font-semibold tracking-tight m-0">
        {{ (id() ? 'recipes.form.editTitle' : 'recipes.form.createTitle') | translate }}
      </h1>

      <!-- Basics -->
      <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-5">
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.title' | translate }}</label>
          <input pInputText pSize="small" formControlName="title" class="w-full" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.description' | translate }}</label>
          <textarea pTextarea pSize="small" formControlName="description" rows="3" class="w-full"></textarea>
        </div>
        <div class="grid grid-cols-2 sm:grid-cols-3 gap-4">
          <div class="flex flex-col gap-1.5">
            <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.status' | translate }}<app-info-hint [text]="'recipes.hint.status' | translate" /></label>
            <p-select size="small" formControlName="status" [options]="vocab.statusOptions()" optionLabel="label" optionValue="value" styleClass="w-full" />
          </div>
          <div class="flex flex-col gap-1.5">
            <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.course' | translate }}<app-info-hint [text]="'recipes.hint.course' | translate" /></label>
            <p-select size="small" formControlName="course" [options]="vocab.courseOptionsWithEmpty()" optionLabel="label" optionValue="value" styleClass="w-full" />
          </div>
          <div class="flex flex-col gap-1.5">
            <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.difficulty' | translate }}</label>
            <p-select size="small" formControlName="difficulty" [options]="vocab.difficultyOptions()" optionLabel="label" optionValue="value" styleClass="w-full" [showClear]="true" />
          </div>
          <div class="flex flex-col gap-1.5">
            <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.priceLevel' | translate }}</label>
            <p-select size="small" formControlName="priceLevel" [options]="vocab.priceLevelOptions()" optionLabel="label" optionValue="value" styleClass="w-full" [showClear]="true" />
          </div>
          <div class="flex flex-col gap-1.5">
            <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.cuisine' | translate }}<app-info-hint [text]="'recipes.hint.cuisine' | translate" /></label>
            <app-combobox
              [options]="cuisineNames()"
              [value]="cuisineValue()"
              (valueChange)="cuisineValue.set($event)"
              [placeholder]="'recipes.field.pickOrType' | translate" />
          </div>
          <div class="flex flex-col gap-1.5">
            <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.servings' | translate }}<app-info-hint [text]="'recipes.hint.servings' | translate" /></label>
            <p-inputnumber formControlName="servings" [min]="0" styleClass="w-full" [inputStyleClass]="'w-full !py-1.5 !text-sm'" />
          </div>
        </div>
      </section>

      <!-- Times & scores -->
      <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 grid grid-cols-2 sm:grid-cols-3 gap-4">
        <div class="flex flex-col gap-1.5">
          <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.prepTime' | translate }}<app-info-hint [text]="'recipes.hint.prepTime' | translate" /></label>
          <p-inputnumber formControlName="prepTimeMinutes" [min]="0" styleClass="w-full" [inputStyleClass]="'w-full !py-1.5 !text-sm'" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.cookTime' | translate }}<app-info-hint [text]="'recipes.hint.cookTime' | translate" /></label>
          <p-inputnumber formControlName="cookTimeMinutes" [min]="0" styleClass="w-full" [inputStyleClass]="'w-full !py-1.5 !text-sm'" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.restTime' | translate }}<app-info-hint [text]="'recipes.hint.restTime' | translate" /></label>
          <p-inputnumber formControlName="restTimeMinutes" [min]="0" styleClass="w-full" [inputStyleClass]="'w-full !py-1.5 !text-sm'" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.nutriScore' | translate }}<app-info-hint [text]="'recipes.hint.nutriScore' | translate" /></label>
          <p-select size="small" formControlName="nutriScore" [options]="vocab.scoreOptions()" optionLabel="label" optionValue="value" styleClass="w-full" [showClear]="true" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.greenScore' | translate }}<app-info-hint [text]="'recipes.hint.greenScore' | translate" /></label>
          <p-select size="small" formControlName="greenScore" [options]="vocab.scoreOptions()" optionLabel="label" optionValue="value" styleClass="w-full" [showClear]="true" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.calories' | translate }}</label>
          <p-inputnumber formControlName="caloriesKcal" [min]="0" styleClass="w-full" [inputStyleClass]="'w-full !py-1.5 !text-sm'" />
        </div>
      </section>

      <!-- Diets, categories, tags, utensils -->
      <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-5">
        <div class="flex flex-col gap-1.5">
          <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.diets' | translate }}<app-info-hint [text]="'recipes.hint.diets' | translate" /></label>
          <p-multiselect size="small" display="chip" [options]="vocab.dietOptions()" optionLabel="label" optionValue="value" [(ngModel)]="diets" [ngModelOptions]="{ standalone: true }" styleClass="w-full" [placeholder]="'recipes.field.diets' | translate" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.categories' | translate }}</label>
          <app-combobox
            [multiple]="true"
            [options]="categoryNames()"
            [values]="categories()"
            (valuesChange)="categories.set($event)"
            [placeholder]="'recipes.field.addCategory' | translate" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.tags' | translate }}</label>
          <app-combobox
            [multiple]="true"
            [options]="tagNames()"
            [values]="tags()"
            (valuesChange)="tags.set($event)"
            [placeholder]="'recipes.field.addTag' | translate" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.utensils' | translate }}</label>
          <app-combobox
            [multiple]="true"
            [options]="utensilNames()"
            [values]="utensils()"
            (valuesChange)="utensils.set($event)"
            imageKind="utensil"
            [idResolver]="utensilIdResolver"
            [placeholder]="'recipes.field.addUtensil' | translate" />
        </div>
      </section>

      <!-- Ingredients -->
      <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-3">
        <div class="flex items-center justify-between">
          <h2 class="text-base font-semibold m-0">{{ 'recipes.field.ingredients' | translate }}</h2>
          <p-button type="button" size="small" severity="secondary" [text]="true" icon="pi pi-plus" [label]="'recipes.form.addIngredient' | translate" (onClick)="addIngredient()" />
        </div>
        @if (ingredients.length) {
          <table class="w-full border-collapse">
            <thead>
              <tr class="text-left text-[11px] uppercase tracking-wide text-surface-500">
                <th class="font-medium pb-2 pr-2">{{ 'recipes.field.ingredient' | translate }}</th>
                <th class="font-medium pb-2 pr-2 w-20">{{ 'recipes.field.qty' | translate }}</th>
                <th class="font-medium pb-2 pr-2 w-24">{{ 'recipes.field.unit' | translate }}</th>
                <th class="font-medium pb-2 pr-2">{{ 'recipes.field.note' | translate }}</th>
                <th class="w-8"></th>
              </tr>
            </thead>
            <tbody formArrayName="ingredients">
              @for (ing of ingredients.controls; track $index) {
                <tr [formGroupName]="$index" class="align-top">
                  <td class="py-1 pr-2">
                    <app-combobox
                      [options]="ingredientNames()"
                      [value]="$any(ing).controls.name.value"
                      (valueChange)="$any(ing).controls.name.setValue($event)"
                      imageKind="ingredient"
                      [idResolver]="ingredientIdResolver"
                      [placeholder]="'recipes.field.ingredientName' | translate" />
                  </td>
                  <td class="py-1 pr-2"><p-inputnumber formControlName="quantity" styleClass="w-full" [inputStyleClass]="'w-full !py-1.5 !text-sm'" /></td>
                  <td class="py-1 pr-2"><input pInputText pSize="small" formControlName="unit" class="w-full" /></td>
                  <td class="py-1 pr-2"><input pInputText pSize="small" formControlName="note" class="w-full" /></td>
                  <td class="py-1 text-center">
                    <button type="button" class="text-surface-400 hover:text-red-500 px-1" (click)="removeIngredient($index)">
                      <i class="pi pi-trash"></i>
                    </button>
                  </td>
                </tr>
              }
            </tbody>
          </table>
        }
      </section>

      <!-- Steps -->
      <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-3">
        <div class="flex items-center justify-between">
          <h2 class="text-base font-semibold m-0">{{ 'recipes.field.steps' | translate }}</h2>
          <p-button type="button" size="small" severity="secondary" [text]="true" icon="pi pi-plus" [label]="'recipes.form.addStep' | translate" (onClick)="addStep()" />
        </div>
        <div formArrayName="steps" class="flex flex-col gap-3">
          @for (st of steps.controls; track $index) {
            <div
              [formGroupName]="$index"
              (dragover)="onStepDragOver($event, $index)"
              (drop)="onStepDrop($index)"
              class="flex flex-col gap-2 rounded-lg bg-surface-50 dark:bg-surface-800/40 p-3 transition-shadow"
              [class.opacity-40]="dragStepIndex() === $index"
              [class.ring-2]="dragOverStepIndex() === $index && dragStepIndex() !== $index"
              [class.ring-primary-400]="dragOverStepIndex() === $index && dragStepIndex() !== $index">
              <div class="flex items-center gap-2">
                <span
                  draggable="true"
                  (dragstart)="dragStepIndex.set($index)"
                  (dragend)="onStepDragEnd()"
                  class="inline-flex cursor-grab active:cursor-grabbing text-surface-400 hover:text-surface-600 dark:hover:text-surface-300"
                  [title]="'recipes.form.dragStep' | translate">
                  <i class="pi pi-ellipsis-v text-sm"></i>
                  <i class="pi pi-ellipsis-v text-sm -ml-[7px]"></i>
                </span>
                <span class="inline-flex items-center justify-center w-6 h-6 rounded-full bg-primary-500 text-white text-xs shrink-0">{{ $index + 1 }}</span>
                <input pInputText pSize="small" formControlName="title" [placeholder]="'recipes.field.stepTitle' | translate" class="flex-1" />
                <p-inputnumber formControlName="durationMinutes" [placeholder]="'recipes.field.min' | translate" styleClass="w-24" [inputStyleClass]="'w-full !py-1.5 !text-sm'" />
                <button type="button" class="text-surface-400 hover:text-red-500 px-1" (click)="removeStep($index)">
                  <i class="pi pi-trash"></i>
                </button>
              </div>
              <textarea pTextarea pSize="small" formControlName="instruction" rows="2" [placeholder]="'recipes.field.stepInstruction' | translate" class="w-full"></textarea>
            </div>
          }
        </div>
      </section>

      <!-- Images -->
      <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-base font-semibold m-0">{{ 'recipes.images.title' | translate }}</h2>
          <div class="flex items-center gap-2">
            <p-select size="small" [options]="imageRoleOptions()" optionLabel="label" optionValue="value" [(ngModel)]="uploadRole" [ngModelOptions]="{ standalone: true }" styleClass="w-32" />
            <input #recipeFileInput type="file" accept="image/*" class="hidden" (change)="onImageSelected($event)" />
            <p-button size="small" icon="pi pi-upload" [label]="'recipes.images.upload' | translate" (onClick)="recipeFileInput.click()" />
          </div>
        </div>
        @if (id()) {
          @if (formImages().length) {
            <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
              @for (img of formImages(); track img.id) {
                <div class="relative group aspect-square rounded-lg overflow-hidden border border-surface-200 dark:border-surface-800">
                  <app-auth-image [load]="imageLoader(img)" [alt]="img.fileName ?? ''" />
                  <span class="absolute top-1 left-1 px-1.5 py-0.5 rounded text-[10px] bg-black/60 text-white">{{ img.role }}</span>
                  <button type="button" class="absolute top-1 right-1 w-6 h-6 rounded bg-black/60 text-white opacity-0 group-hover:opacity-100 transition-opacity" (click)="deleteImage(img)"><i class="pi pi-times text-xs"></i></button>
                </div>
              }
            </div>
          } @else {
            <p class="text-sm text-surface-500 m-0">{{ 'recipes.images.empty' | translate }}</p>
          }
        } @else {
          @if (stagedFiles().length) {
            <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
              @for (s of stagedFiles(); track s.url) {
                <div class="relative group aspect-square rounded-lg overflow-hidden border border-surface-200 dark:border-surface-800">
                  <img [src]="s.url" [alt]="s.file.name" class="w-full h-full object-cover" />
                  <span class="absolute top-1 left-1 px-1.5 py-0.5 rounded text-[10px] bg-black/60 text-white">{{ s.role }}</span>
                  <button type="button" class="absolute top-1 right-1 w-6 h-6 rounded bg-black/60 text-white opacity-0 group-hover:opacity-100 transition-opacity" (click)="removeStaged(s)"><i class="pi pi-times text-xs"></i></button>
                </div>
              }
            </div>
            <p class="text-xs text-surface-500 m-0">{{ 'recipes.images.stagedHint' | translate }}</p>
          } @else {
            <p class="text-sm text-surface-500 m-0">{{ 'recipes.images.stagedEmpty' | translate }}</p>
          }
        }
      </section>

      <!-- Source & private note -->
      <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-5">
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.sourceLink' | translate }}</label>
          <input pInputText pSize="small" formControlName="sourceLink" class="w-full" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.note' | translate }}<app-info-hint [text]="'recipes.hint.note' | translate" /></label>
          <textarea pTextarea pSize="small" formControlName="note" rows="2" class="w-full"></textarea>
          <small class="text-surface-500">{{ 'recipes.field.notePrivate' | translate }}</small>
        </div>
      </section>

      <div class="flex justify-end gap-2">
        <p-button type="button" severity="secondary" [text]="true" [label]="'common.cancel' | translate" [routerLink]="['/app/recipes']" />
        <p-button type="submit" [label]="'common.save' | translate" [loading]="saving()" [disabled]="saving() || form.invalid" />
      </div>
    </form>
  `,
})
export class RecipeFormComponent implements OnInit {
  private readonly recipesApi = inject(RecipesService);
  private readonly referencesApi = inject(ReferencesService);
  private readonly ingredientsApi = inject(IngredientsService);
  private readonly utensilsApi = inject(UtensilsService);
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

  /** lower(name) → library id, to show a thumbnail for known ingredients/utensils. */
  private readonly ingredientIdMap = signal<Map<string, string>>(new Map());
  private readonly utensilIdMap = signal<Map<string, string>>(new Map());

  /** Bound to the combobox thumbnail resolver inputs (stable references). */
  protected readonly ingredientIdResolver = (name: string): string | undefined =>
    this.ingredientIdByName(name);
  protected readonly utensilIdResolver = (name: string): string | undefined =>
    this.utensilIdByName(name);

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

  protected onStepDragOver(event: DragEvent, index: number): void {
    event.preventDefault();
    this.dragOverStepIndex.set(index);
  }

  protected onStepDrop(index: number): void {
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
  protected imageLoader(img: RecipesRecipeImage): (() => Observable<Blob>) | null {
    const recipeId = this.id();
    if (!recipeId || !img.id) {
      return null;
    }
    const imageId = img.id;
    return () => this.recipesApi.downloadRecipeImage(recipeId, imageId);
  }

  protected onImageSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) {
      return;
    }
    const recipeId = this.id();
    if (recipeId) {
      this.recipesApi.uploadRecipeImage(recipeId, file, this.uploadRole).subscribe({
        next: () => {
          input.value = '';
          this.toast('recipes.images.uploaded');
          this.loadImages();
        },
        error: (err: ApiError) => this.error(err),
      });
    } else {
      this.stagedFiles.set([
        ...this.stagedFiles(),
        { file, url: URL.createObjectURL(file), role: this.uploadRole },
      ]);
      input.value = '';
    }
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
    this.ingredientsApi.listIngredients(undefined, 200).subscribe((list) => {
      this.ingredientNames.set(list.map((i) => i.name ?? '').filter(Boolean));
      this.ingredientIdMap.set(this.buildIdMap(list));
    });
    this.utensilsApi.listUtensils(undefined, 200).subscribe((list) => {
      this.utensilNames.set(list.map((u) => u.name ?? '').filter(Boolean));
      this.utensilIdMap.set(this.buildIdMap(list));
    });
  }

  private buildIdMap(list: Array<{ id?: string; name?: string }>): Map<string, string> {
    const map = new Map<string, string>();
    for (const entry of list) {
      if (entry.id && entry.name) {
        map.set(entry.name.trim().toLowerCase(), entry.id);
      }
    }
    return map;
  }

  protected ingredientIdByName(name: string | null | undefined): string | undefined {
    return name ? this.ingredientIdMap().get(name.trim().toLowerCase()) : undefined;
  }
  protected utensilIdByName(name: string | null | undefined): string | undefined {
    return name ? this.utensilIdMap().get(name.trim().toLowerCase()) : undefined;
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
