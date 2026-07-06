import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink, Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Observable } from 'rxjs';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { Select } from 'primeng/select';
import { ProgressSpinner } from 'primeng/progressspinner';

import {
  RecipesRecipeImage,
  RecipesRecipeShare,
  RecipesRecipeWithRelations,
  RecipesService,
  RecipeSharingService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import {
  ShareEntry,
  SharePanelComponent,
  ShareRequest,
} from '@shared/components/share-panel/share-panel.component';
import { VocabService } from '@shared/vocab/vocab.service';

@Component({
  selector: 'app-recipe-detail',
  imports: [
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    Select,
    ProgressSpinner,
    AuthImageComponent,
    LibraryThumbComponent,
    SharePanelComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (loading()) {
      <div class="flex justify-center py-16">
        <p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" />
      </div>
    } @else if (recipe(); as r) {
      <div class="flex flex-col gap-6">
        <a routerLink="/app/recipes" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
          <i class="pi pi-arrow-left text-xs"></i>{{ 'recipes.title' | translate }}
        </a>

        <header class="flex flex-wrap items-start justify-between gap-3">
          <div class="flex flex-col gap-1">
            <h1 class="text-2xl font-semibold tracking-tight m-0">{{ r.title }}</h1>
            @if (r.description) {
              <p class="text-surface-500 dark:text-surface-400 m-0">{{ r.description }}</p>
            }
          </div>
          <div class="flex items-center gap-2">
            <p-button size="small" severity="secondary" icon="pi pi-share-alt" [label]="'share.title' | translate" (onClick)="openShare()" />
            <p-button size="small" severity="secondary" icon="pi pi-pencil" [label]="'common.edit' | translate" [routerLink]="['/app/recipes', r.id, 'edit']" />
            <p-button size="small" severity="danger" [text]="true" icon="pi pi-trash" (onClick)="confirmDelete()" />
          </div>
        </header>

        <!-- meta -->
        <div class="flex flex-wrap gap-2 text-xs">
          @if (r.course) {
            <span class="px-2.5 py-1 rounded-full bg-primary-50 dark:bg-primary-500/10 text-primary-600 dark:text-primary-400">{{ 'vocab.course.' + r.course | translate }}</span>
          }
          @if (r.difficulty) {
            <span class="px-2.5 py-1 rounded-full bg-surface-100 dark:bg-surface-800">{{ 'vocab.difficulty.' + r.difficulty | translate }}</span>
          }
          @if (r.priceLevel) {
            <span class="px-2.5 py-1 rounded-full bg-surface-100 dark:bg-surface-800">{{ 'vocab.priceLevel.' + r.priceLevel | translate }}</span>
          }
          @for (d of r.diets ?? []; track d) {
            <span class="px-2.5 py-1 rounded-full bg-green-50 dark:bg-green-500/10 text-green-600 dark:text-green-400">{{ 'vocab.diet.' + d | translate }}</span>
          }
          @if (r.totalTimeMinutes) {
            <span class="px-2.5 py-1 rounded-full bg-surface-100 dark:bg-surface-800"><i class="pi pi-clock text-[10px]"></i> {{ r.totalTimeMinutes }}'</span>
          }
        </div>

        <!-- images gallery -->
        <section class="flex flex-col gap-3">
          <div class="flex items-center justify-between">
            <h2 class="text-base font-semibold m-0">{{ 'recipes.images.title' | translate }}</h2>
            <div class="flex items-center gap-2">
              <p-select size="small" [options]="roleOptions()" optionLabel="label" optionValue="value" [(ngModel)]="uploadRole" [ngModelOptions]="{ standalone: true }" styleClass="w-32" />
              <input #detailFileInput type="file" accept="image/*" class="hidden" (change)="upload($event)" />
              <p-button size="small" icon="pi pi-upload" [label]="'recipes.images.upload' | translate" (onClick)="detailFileInput.click()" />
            </div>
          </div>
          @if ((r.images ?? []).length) {
            <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
              @for (img of r.images ?? []; track img.id) {
                <div class="relative group aspect-square rounded-lg overflow-hidden border border-surface-200 dark:border-surface-800">
                  <app-auth-image [load]="imgLoader(r.id!, img)" [alt]="img.fileName ?? ''" />
                  <span class="absolute top-1 left-1 px-1.5 py-0.5 rounded text-[10px] bg-black/60 text-white">{{ img.role }}</span>
                  <button type="button" class="absolute top-1 right-1 w-6 h-6 rounded bg-black/60 text-white opacity-0 group-hover:opacity-100 transition-opacity" (click)="deleteImage(img)">
                    <i class="pi pi-times text-xs"></i>
                  </button>
                </div>
              }
            </div>
          } @else {
            <p class="text-sm text-surface-500 m-0">{{ 'recipes.images.empty' | translate }}</p>
          }
        </section>

        <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
          <!-- ingredients -->
          <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-5 flex flex-col gap-3">
            <h2 class="text-base font-semibold m-0">{{ 'recipes.field.ingredients' | translate }}</h2>
            <ul class="flex flex-col gap-1.5 text-sm">
              @for (ing of r.ingredients ?? []; track ing.id) {
                <li class="flex items-center gap-2">
                  <app-library-thumb kind="ingredient" [id]="ing.ingredientId" size="1.4rem" />
                  <span>
                    @if (ing.quantity) { <strong>{{ ing.quantity }}</strong> }
                    {{ ing.unit }} {{ ing.name }}
                    @if (ing.note) { <span class="text-surface-400">({{ ing.note }})</span> }
                  </span>
                </li>
              } @empty {
                <li class="text-surface-500">{{ 'recipes.emptyIngredients' | translate }}</li>
              }
            </ul>
          </section>

          <!-- steps -->
          <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-5 flex flex-col gap-3 lg:col-span-2">
            <h2 class="text-base font-semibold m-0">{{ 'recipes.field.steps' | translate }}</h2>
            <ol class="flex flex-col gap-3">
              @for (st of orderedSteps(); track st.id) {
                <li class="flex gap-3">
                  <span class="inline-flex items-center justify-center w-6 h-6 rounded-full bg-primary-500 text-white text-xs shrink-0">{{ $index + 1 }}</span>
                  <div class="flex flex-col gap-0.5">
                    @if (st.title) { <span class="text-sm font-medium">{{ st.title }}</span> }
                    <span class="text-sm text-surface-600 dark:text-surface-300">{{ st.instruction }}</span>
                    @if (st.durationMinutes) { <span class="text-xs text-surface-400">{{ st.durationMinutes }}'</span> }
                  </div>
                </li>
              } @empty {
                <li class="text-surface-500 text-sm">{{ 'recipes.emptySteps' | translate }}</li>
              }
            </ol>
          </section>
        </div>

        @if ((r.utensils ?? []).length) {
          <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-5 flex flex-col gap-3">
            <h2 class="text-base font-semibold m-0">{{ 'recipes.field.utensils' | translate }}</h2>
            <div class="flex flex-wrap gap-2">
              @for (u of r.utensils ?? []; track u.id) {
                <span class="inline-flex items-center gap-2 pl-1.5 pr-3 py-1 rounded-full bg-surface-100 dark:bg-surface-800 text-sm">
                  <app-library-thumb kind="utensil" [id]="u.id" size="1.4rem" />
                  {{ u.name }}
                </span>
              }
            </div>
          </section>
        }

        @if (r.note) {
          <section class="rounded-xl border border-amber-200 dark:border-amber-500/30 bg-amber-50 dark:bg-amber-500/10 p-5">
            <h2 class="text-sm font-semibold m-0 mb-1">{{ 'recipes.field.note' | translate }}</h2>
            <p class="text-sm m-0">{{ r.note }}</p>
          </section>
        }
      </div>

      <p-dialog [visible]="shareOpen()" (visibleChange)="shareOpen.set($event)" [modal]="true" [style]="{ width: '30rem' }" [header]="'share.title' | translate">
        <app-share-panel
          [shares]="shareEntries()"
          [allowIncludeNote]="true"
          [saving]="sharing()"
          (add)="doShare($event)"
          (remove)="doUnshare($event)" />
      </p-dialog>
    }
  `,
})
export class RecipeDetailComponent implements OnInit {
  private readonly recipesApi = inject(RecipesService);
  private readonly sharingApi = inject(RecipeSharingService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  protected readonly vocab = inject(VocabService);

  readonly id = input.required<string>();

  protected readonly recipe = signal<RecipesRecipeWithRelations | null>(null);
  protected readonly loading = signal(false);
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<RecipesRecipeShare[]>([]);
  protected uploadRole = 'gallery';

  protected readonly roleOptions = computed(() =>
    (['cover', 'gallery'] as const).map((value) => ({
      label: this.vocab.label('recipes.images.role.', value),
      value,
    })),
  );

  protected readonly orderedSteps = computed(() =>
    [...(this.recipe()?.steps ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );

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

  protected imgLoader(recipeId: string, img: RecipesRecipeImage): (() => Observable<Blob>) | null {
    if (!img.id) {
      return null;
    }
    const imageId = img.id;
    return () => this.recipesApi.downloadRecipeImage(recipeId, imageId);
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

  protected upload(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    const id = this.recipe()?.id;
    if (!file || !id) {
      return;
    }
    this.recipesApi.uploadRecipeImage(id, file, this.uploadRole).subscribe({
      next: () => {
        input.value = '';
        this.toast('recipes.images.uploaded');
        this.load();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected deleteImage(img: RecipesRecipeImage): void {
    const id = this.recipe()?.id;
    if (!id || !img.id) {
      return;
    }
    this.recipesApi.deleteRecipeImage(id, img.id).subscribe({
      next: () => this.load(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('recipes.deleteConfirmHeader'),
      message: this.translate.instant('recipes.deleteConfirm'),
      icon: 'pi pi-exclamation-triangle',
      acceptButtonStyleClass: 'p-button-danger',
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

  private load(): void {
    this.loading.set(true);
    this.recipesApi.getRecipe(this.id()).subscribe({
      next: (r) => {
        this.recipe.set(r);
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
