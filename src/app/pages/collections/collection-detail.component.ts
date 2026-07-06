import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { ProgressSpinner } from 'primeng/progressspinner';

import {
  RecipeCollectionsService,
  RecipesCollection,
  RecipesCollectionShare,
  RecipesRecipeWithRelations,
} from '@core/api';
import { ApiError } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { apiErrorMessage } from '@core/i18n/error-message';
import {
  ShareEntry,
  SharePanelComponent,
  ShareRequest,
} from '@shared/components/share-panel/share-panel.component';
import { RecipeCardComponent } from '../recipes/recipe-card.component';

@Component({
  selector: 'app-collection-detail',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    ProgressSpinner,
    SharePanelComponent,
    RecipeCardComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (collection(); as c) {
      <div class="flex flex-col gap-6">
        <a routerLink="/app/collections" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
          <i class="pi pi-arrow-left text-xs"></i>{{ 'collections.title' | translate }}
        </a>

        <header class="flex flex-wrap items-start justify-between gap-3">
          <div class="flex flex-col gap-1">
            <h1 class="text-2xl font-semibold tracking-tight m-0">{{ c.name }}</h1>
            @if (c.description) { <p class="text-surface-500 dark:text-surface-400 m-0">{{ c.description }}</p> }
          </div>
          <div class="flex items-center gap-2">
            <p-button size="small" severity="secondary" icon="pi pi-plus" [label]="'collections.addRecipes' | translate" (onClick)="openPicker()" />
            <p-button size="small" severity="secondary" icon="pi pi-share-alt" [label]="'share.title' | translate" (onClick)="openShare()" />
            <p-button size="small" severity="danger" [text]="true" icon="pi pi-trash" (onClick)="confirmDelete()" />
          </div>
        </header>

        @if (loading()) {
          <div class="flex justify-center py-12"><p-progressspinner strokeWidth="4" [style]="{ width: '2.25rem', height: '2.25rem' }" /></div>
        } @else if (recipes().length === 0) {
          <div class="rounded-xl border border-dashed border-surface-300 dark:border-surface-700 py-16 text-center text-surface-500">{{ 'collections.emptyRecipes' | translate }}</div>
        } @else {
          <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            @for (r of recipes(); track r.id) {
              <div class="flex flex-col gap-2">
                <app-recipe-card [recipe]="r" (open)="openRecipe(r)" />
                <p-button size="small" severity="danger" [text]="true" icon="pi pi-times" [label]="'collections.remove' | translate" (onClick)="removeRecipe(r)" />
              </div>
            }
          </div>
        }
      </div>

      <!-- Recipe picker -->
      <p-dialog [visible]="pickerOpen()" (visibleChange)="pickerOpen.set($event)" [modal]="true" [style]="{ width: '34rem' }" [header]="'collections.addRecipes' | translate">
        <span class="relative w-full block mb-3">
          <i class="pi pi-search absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 text-xs"></i>
          <input pInputText [formControl]="pickerSearch" [placeholder]="'recipes.searchPlaceholder' | translate" class="w-full !pl-9" />
        </span>
        <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800 max-h-96 overflow-auto">
          @for (r of pickerResults(); track r.id) {
            <li class="flex items-center gap-3 py-2">
              <span class="flex-1 text-sm truncate">{{ r.title }}</span>
              @if (inCollection(r.id); as present) {
                <span class="text-xs text-green-500"><i class="pi pi-check"></i></span>
              } @else {
                <p-button size="small" [text]="true" icon="pi pi-plus" (onClick)="addRecipe(r)" />
              }
            </li>
          } @empty {
            <li class="py-4 text-center text-sm text-surface-500">{{ 'recipes.empty' | translate }}</li>
          }
        </ul>
      </p-dialog>

      <!-- Share -->
      <p-dialog [visible]="shareOpen()" (visibleChange)="shareOpen.set($event)" [modal]="true" [style]="{ width: '30rem' }" [header]="'share.title' | translate">
        <app-share-panel [shares]="shareEntries()" [allowIncludeNote]="true" [saving]="sharing()" (add)="doShare($event)" (remove)="doUnshare($event)" />
      </p-dialog>
    }
  `,
})
export class CollectionDetailComponent implements OnInit {
  private readonly api = inject(RecipeCollectionsService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly id = input.required<string>();

  protected readonly collection = signal<RecipesCollection | null>(null);
  protected readonly recipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly loading = signal(false);
  protected readonly pickerOpen = signal(false);
  protected readonly pickerResults = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<RecipesCollectionShare[]>([]);

  protected readonly pickerSearch = new FormControl('', { nonNullable: true });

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
    this.api.getCollection(this.id()).subscribe((c) => this.collection.set(c));
    this.loadRecipes();
    this.pickerSearch.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.searchRecipes());
  }

  protected inCollection(recipeId?: string): boolean {
    return this.recipes().some((r) => r.id === recipeId);
  }

  protected openRecipe(r: RecipesRecipeWithRelations): void {
    if (r.id) {
      void this.router.navigate(['/app/recipes', r.id]);
    }
  }

  protected openPicker(): void {
    this.pickerOpen.set(true);
    this.searchRecipes();
  }

  protected addRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    this.api.addRecipeToCollection(this.id(), r.id).subscribe({
      next: () => this.loadRecipes(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected removeRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    this.api.removeRecipeFromCollection(this.id(), r.id).subscribe({
      next: () => this.loadRecipes(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openShare(): void {
    this.shareOpen.set(true);
    this.api.listCollectionShares(this.id()).subscribe((s) => this.shares.set(s));
  }

  protected doShare(req: ShareRequest): void {
    this.sharing.set(true);
    this.api
      .shareCollection(this.id(), { email: req.email, permission: req.permission, includeNote: req.includeNote })
      .subscribe({
        next: () => {
          this.sharing.set(false);
          this.toast('share.shared');
          this.api.listCollectionShares(this.id()).subscribe((s) => this.shares.set(s));
        },
        error: (err: ApiError) => {
          this.sharing.set(false);
          this.error(err);
        },
      });
  }

  protected doUnshare(userId: string): void {
    this.api.unshareCollection(this.id(), userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listCollectionShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('collections.deleteConfirmHeader'),
      message: this.translate.instant('collections.deleteConfirm'),
      icon: 'pi pi-exclamation-triangle',
      acceptButtonStyleClass: 'p-button-danger',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => this.doDelete(),
    });
  }

  private doDelete(): void {
    this.api.deleteCollection(this.id()).subscribe({
      next: () => {
        this.toast('collections.deleted');
        void this.router.navigate(['/app/collections']);
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  private loadRecipes(): void {
    this.loading.set(true);
    this.facade.collectionRecipes(this.id(), { limit: 200 }).subscribe({
      next: (res) => {
        this.recipes.set(res.items ?? []);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  private searchRecipes(): void {
    this.facade
      .list({ q: this.pickerSearch.value.trim() || undefined, limit: 20 })
      .subscribe((res) => this.pickerResults.set(res.items ?? []));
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
