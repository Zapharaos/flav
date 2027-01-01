import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Checkbox } from 'primeng/checkbox';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { concatMap, defaultIfEmpty, from, ignoreElements, map, mergeMap, Observable, range, reduce, switchMap } from 'rxjs';

import { RecipeSharingService, RecipesRecipeWithRelations, RecipesService } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { IMAGE_SMALL } from '@core/images/image-cache.service';
import { RecipeFacade } from '@core/recipes';
import { normalize } from '@core/search/command-match';
import { VocabService } from '@shared/vocab/vocab.service';
import { RecipeCoverComponent } from '../recipes/recipe-cover.component';

/** Most recipes the server returns at once. */
const RECIPES_PER_REQUEST = 200;

/** Most recipes published at the same time. */
const PUBLISH_CONCURRENCY = 4;

/**
 * Asked right after joining or creating a family, and on request from its page: only new
 * recipes are shared by default, so the ones written before can be shared here, all at once
 * or picked from a list. Drafts stay private even when shared, so it offers to publish them.
 */
@Component({
  selector: 'app-share-existing-dialog',
  imports: [FormsModule, TranslatePipe, ButtonModule, Checkbox, Dialog, InputText, RecipeCoverComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p-dialog [visible]="true" (visibleChange)="closed.emit()" [modal]="true" [draggable]="false"
      [style]="{ width: '32rem' }" [breakpoints]="{ '640px': '95vw' }"
      [header]="'family.shareExisting.title' | translate: { family: familyName() }">
      @if (recipes(); as all) {
        <div class="flex flex-col gap-3">
          <span class="relative">
            <i class="pi pi-search absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 text-xs"></i>
            <input pInputText pSize="small" [ngModel]="query()" (ngModelChange)="query.set($event)"
              [placeholder]="'recipes.searchPlaceholder' | translate"
              [attr.aria-label]="'recipes.searchPlaceholder' | translate" class="w-full !pl-9" />
          </span>
          @if (shown().length) {
            <label class="flex items-center gap-3 px-2 text-sm font-medium cursor-pointer">
              <p-checkbox [binary]="true" [ngModel]="allShownSelected()" (ngModelChange)="select(shown(), $event)" />
              {{ 'family.shareExisting.selectAll' | translate }}
            </label>
          }
          <ul class="flex flex-col max-h-[45vh] overflow-y-auto border-y border-surface-200 dark:border-surface-800 py-1 m-0">
            @for (r of shown(); track r.id) {
              <li>
                <label class="flex items-center gap-3 px-2 py-2 text-sm rounded cursor-pointer hover:bg-surface-100 dark:hover:bg-surface-800">
                  <p-checkbox [binary]="true" [ngModel]="selected().has(r.id!)" (ngModelChange)="select([r], $event)" />
                  <span class="w-12 h-12 rounded-lg overflow-hidden bg-surface-100 dark:bg-surface-800 shrink-0">
                    <!-- The list is not paged: load the pictures as they scroll in. -->
                    @defer (on viewport) {
                      <app-recipe-cover [recipe]="r" [size]="smallImage" />
                    } @placeholder {
                      <span class="block w-full h-full"></span>
                    }
                  </span>
                  <span class="flex flex-col min-w-0">
                    <span class="font-medium line-clamp-2">{{ r.title }}</span>
                    @if (details(r); as text) {
                      <span class="text-xs text-surface-500 truncate">{{ text }}</span>
                    }
                  </span>
                  @if (r.status === 'draft') {
                    <span class="ml-auto shrink-0 text-xs text-surface-500">{{ 'vocab.status.draft' | translate }}</span>
                  }
                </label>
              </li>
            } @empty {
              <li class="py-6 text-center text-sm text-surface-500">{{ 'family.shareExisting.noMatch' | translate }}</li>
            }
          </ul>
        </div>
      } @else {
        <p class="m-0">{{ 'family.shareExisting.message' | translate: { count: total() } }}</p>
      }
      @if (draftCount(); as count) {
        <label class="flex items-start gap-3 mt-4 text-sm cursor-pointer">
          <p-checkbox [binary]="true" [ngModel]="publishDrafts()" (ngModelChange)="publishDrafts.set($event)" />
          <span>{{ 'family.shareExisting.publishDrafts' | translate: { count } }}</span>
        </label>
      }
      <ng-template #footer>
        <div class="flex flex-wrap justify-end gap-2">
          <p-button size="small" severity="secondary" [text]="true" [label]="'family.shareExisting.reject' | translate" (onClick)="closed.emit()" />
          @if (recipes()) {
            <p-button size="small" [label]="'family.shareExisting.acceptSome' | translate: { count: selected().size }"
              [loading]="busy()" [disabled]="busy() || !selected().size" (onClick)="shareSelected()" />
          } @else {
            <p-button size="small" severity="secondary" [outlined]="true" [label]="'family.shareExisting.choose' | translate" [disabled]="busy()" (onClick)="choose()" />
            <p-button size="small" [label]="'family.shareExisting.accept' | translate" [loading]="busy()" [disabled]="busy()" (onClick)="shareAll()" />
          }
        </div>
      </ng-template>
    </p-dialog>
  `,
})
export class ShareExistingDialogComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly sharing = inject(RecipeSharingService);
  private readonly recipesApi = inject(RecipesService);
  private readonly messages = inject(MessageService);
  private readonly translate = inject(TranslateService);
  private readonly vocab = inject(VocabService);
  protected readonly smallImage = IMAGE_SMALL;

  readonly familyId = input.required<string>();
  readonly familyName = input('');
  /** How many recipes the user has. */
  readonly total = input.required<number>();
  readonly closed = output<void>();

  protected readonly busy = signal(false);
  /** Null until the user asks to choose. */
  protected readonly recipes = signal<RecipesRecipeWithRelations[] | null>(null);
  protected readonly selected = signal<ReadonlySet<string>>(new Set());
  protected readonly query = signal('');
  protected readonly shown = computed(() => {
    const q = normalize(this.query()).trim();
    return (this.recipes() ?? []).filter((r) => normalize(r.title ?? '').includes(q));
  });
  protected readonly allShownSelected = computed(() =>
    this.shown().every((r) => this.selected().has(r.id!)),
  );

  protected readonly publishDrafts = signal(true);
  private readonly totalDrafts = signal(0);
  /** Drafts about to be shared. */
  protected readonly draftCount = computed(() => {
    const all = this.recipes();
    return all
      ? all.filter((r) => r.status === 'draft' && this.selected().has(r.id!)).length
      : this.totalDrafts();
  });

  ngOnInit(): void {
    this.facade
      .list({ status: ['draft'], limit: 1 })
      .subscribe(({ total }) => this.totalDrafts.set(total ?? 0));
  }

  /** Course, cuisine and time, to tell apart recipes with close names. */
  protected details(r: RecipesRecipeWithRelations): string {
    return [
      this.vocab.label('vocab.course.', r.course),
      r.cuisine?.name,
      r.totalTimeMinutes && `${r.totalTimeMinutes} ${this.translate.instant('recipes.field.min')}`,
    ]
      .filter(Boolean)
      .join(' · ');
  }

  protected choose(): void {
    this.busy.set(true);
    this.loadAll().subscribe({
      next: (all) => {
        this.busy.set(false);
        this.selected.set(new Set(all.map((r) => r.id!)));
        this.recipes.set(all);
      },
      error: (err: ApiError) => this.fail(err),
    });
  }

  protected select(recipes: RecipesRecipeWithRelations[], on: boolean): void {
    const next = new Set(this.selected());
    for (const r of recipes) {
      if (on) {
        next.add(r.id!);
      } else {
        next.delete(r.id!);
      }
    }
    this.selected.set(next);
  }

  protected shareAll(): void {
    this.run(this.loadAll().pipe(switchMap((all) => this.share(all))));
  }

  protected shareSelected(): void {
    this.run(this.share((this.recipes() ?? []).filter((r) => this.selected().has(r.id!))));
  }

  private loadAll(): Observable<RecipesRecipeWithRelations[]> {
    return range(0, Math.ceil(this.total() / RECIPES_PER_REQUEST)).pipe(
      concatMap((page) =>
        this.facade.list({ limit: RECIPES_PER_REQUEST, offset: page * RECIPES_PER_REQUEST }),
      ),
      map(({ items }) => items ?? []),
      reduce((all, items) => [...all, ...items], [] as RecipesRecipeWithRelations[]),
    );
  }

  private share(recipes: RecipesRecipeWithRelations[]): Observable<unknown> {
    const drafts = this.publishDrafts() ? recipes.filter((r) => r.status === 'draft') : [];
    return this.sharing
      .bulkShareRecipes({ recipeIds: recipes.map((r) => r.id!), familyIds: [this.familyId()] })
      .pipe(switchMap((result) => this.publish(drafts).pipe(defaultIfEmpty(result))));
  }

  private publish(drafts: RecipesRecipeWithRelations[]): Observable<never> {
    return from(drafts).pipe(
      mergeMap((r) => this.recipesApi.patchRecipe(r.id!, { status: 'published' }), PUBLISH_CONCURRENCY),
      ignoreElements(),
    );
  }

  private run(action: Observable<unknown>): void {
    this.busy.set(true);
    action.subscribe({
      next: () => {
        this.messages.add({
          severity: 'success',
          summary: this.translate.instant('toast.success'),
          detail: this.translate.instant('family.shareExisting.done'),
        });
        this.closed.emit();
      },
      error: (err: ApiError) => this.fail(err),
    });
  }

  private fail(err: ApiError): void {
    this.busy.set(false);
    this.messages.add({
      severity: 'error',
      summary: this.translate.instant('toast.error'),
      detail: apiErrorMessage(this.translate, err),
    });
  }
}
