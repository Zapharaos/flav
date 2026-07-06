import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Observable } from 'rxjs';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Select } from 'primeng/select';
import { ProgressSpinner } from 'primeng/progressspinner';

import {
  MealPlansService,
  PlanningMealPlanDetail,
  PlanningMealPlanEntry,
  PlanningMealPlanEntryInput,
  PlanningMealPlanShare,
  RecipesRecipeWithRelations,
} from '@core/api';
import { ApiError } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { apiErrorMessage } from '@core/i18n/error-message';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';
import {
  ShareEntry,
  SharePanelComponent,
  ShareRequest,
} from '@shared/components/share-panel/share-panel.component';
import { canEdit, isOwner } from '@shared/utils/permission';

@Component({
  selector: 'app-meal-plan-detail',
  imports: [
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Select,
    ProgressSpinner,
    OwnerBadgeComponent,
    SharePanelComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (loading()) {
      <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
    } @else if (plan(); as p) {
      <div class="flex flex-col gap-6">
        <a routerLink="/app/meal-plans" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
          <i class="pi pi-arrow-left text-xs"></i>{{ 'mealPlans.title' | translate }}
        </a>

        <header class="flex flex-wrap items-start justify-between gap-3">
          <div class="flex flex-col gap-2">
            <h1 class="text-2xl font-semibold tracking-tight m-0">{{ p.name }}</h1>
            @if (p.description) { <p class="text-surface-500 dark:text-surface-400 m-0">{{ p.description }}</p> }
            @if (!owner()) {
              <app-owner-badge [ownerEmail]="p.ownerEmail" [ownerName]="p.ownerName" [permission]="p.permission" />
            }
          </div>
          @if (owner()) {
            <div class="flex items-center gap-2">
              <p-button size="small" severity="secondary" icon="pi pi-share-alt" [label]="'share.title' | translate" (onClick)="openShare()" />
              <p-button size="small" severity="danger" [text]="true" icon="pi pi-trash" (onClick)="confirmDelete()" />
            </div>
          }
        </header>

        <!-- Add entry -->
        @if (editable()) {
          <div class="rounded-xl border border-surface-200 dark:border-surface-800 p-4 flex flex-wrap items-end gap-2">
            <div class="flex flex-col gap-1.5 flex-1 min-w-[12rem]">
              <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'mealPlans.addRecipe' | translate }}</label>
              <p-select [options]="myRecipes()" optionLabel="title" optionValue="id" [(ngModel)]="selectedRecipeId" [filter]="true" filterBy="title" [showClear]="true" [placeholder]="'mealPlans.pickRecipe' | translate" styleClass="w-full" />
            </div>
            <p-button size="small" icon="pi pi-plus" [label]="'mealPlans.addRecipeBtn' | translate" [disabled]="!selectedRecipeId" (onClick)="addRecipeEntry()" />
            <span class="text-surface-400 text-sm px-1">{{ 'common.or' | translate }}</span>
            <div class="flex flex-col gap-1.5 flex-1 min-w-[12rem]">
              <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'mealPlans.freeText' | translate }}</label>
              <input pInputText [(ngModel)]="freeText" class="w-full" (keydown.enter)="addTextEntry()" />
            </div>
            <p-button size="small" severity="secondary" icon="pi pi-plus" [label]="'mealPlans.addTextBtn' | translate" [disabled]="!freeText.trim()" (onClick)="addTextEntry()" />
          </div>
        }

        <!-- Entries -->
        <ul class="flex flex-col gap-2">
          @for (e of entries(); track e.id; let i = $index) {
            <li class="flex items-center gap-3 rounded-lg border border-surface-200 dark:border-surface-800 p-3">
              <span class="inline-flex items-center justify-center w-6 h-6 rounded-full bg-surface-100 dark:bg-surface-800 text-xs shrink-0">{{ i + 1 }}</span>
              <div class="flex-1 min-w-0">
                @if (e.recipeId) {
                  <span class="text-sm font-medium inline-flex items-center gap-1.5"><i class="pi pi-book text-xs text-primary-500"></i>{{ e.recipeTitle || ('mealPlans.recipe' | translate) }}</span>
                } @else {
                  <span class="text-sm">{{ e.label }}</span>
                }
              </div>
              @if (editable()) {
                <div class="flex items-center gap-1">
                  <p-button size="small" [text]="true" severity="secondary" icon="pi pi-arrow-up" [disabled]="i === 0" (onClick)="move(i, -1)" />
                  <p-button size="small" [text]="true" severity="secondary" icon="pi pi-arrow-down" [disabled]="i === entries().length - 1" (onClick)="move(i, 1)" />
                  <p-button size="small" [text]="true" severity="danger" icon="pi pi-times" (onClick)="removeEntry(e)" />
                </div>
              }
            </li>
          } @empty {
            <li class="py-12 text-center text-sm text-surface-500 rounded-xl border border-dashed border-surface-300 dark:border-surface-700">{{ 'mealPlans.emptyEntries' | translate }}</li>
          }
        </ul>
      </div>

      <p-dialog [visible]="shareOpen()" (visibleChange)="shareOpen.set($event)" [modal]="true" [style]="{ width: '30rem' }" [header]="'share.title' | translate">
        <app-share-panel [shares]="shareEntries()" [saving]="sharing()" (add)="doShare($event)" (remove)="doUnshare($event)" />
      </p-dialog>
    }
  `,
})
export class MealPlanDetailComponent implements OnInit {
  private readonly api = inject(MealPlansService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly id = input.required<string>();

  protected readonly plan = signal<PlanningMealPlanDetail | null>(null);
  protected readonly loading = signal(false);
  protected readonly myRecipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<PlanningMealPlanShare[]>([]);
  protected selectedRecipeId: string | null = null;
  protected freeText = '';

  protected readonly owner = computed(() => isOwner(this.plan()?.permission));
  protected readonly editable = computed(() => canEdit(this.plan()?.permission));
  protected readonly entries = computed(() =>
    [...(this.plan()?.entries ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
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
    this.load();
    this.facade.list({ limit: 200, sortBy: 'title', sortDir: 'asc' }).subscribe((res) =>
      this.myRecipes.set(res.items ?? []),
    );
  }

  protected addRecipeEntry(): void {
    if (!this.selectedRecipeId) {
      return;
    }
    this.mutate(
      this.api.addMealPlanEntry(this.id(), {
        recipeId: this.selectedRecipeId,
        position: this.entries().length,
      }),
    );
    this.selectedRecipeId = null;
  }

  protected addTextEntry(): void {
    const label = this.freeText.trim();
    if (!label) {
      return;
    }
    this.mutate(this.api.addMealPlanEntry(this.id(), { label, position: this.entries().length }));
    this.freeText = '';
  }

  protected removeEntry(e: PlanningMealPlanEntry): void {
    if (e.id) {
      this.mutate(this.api.removeMealPlanEntry(this.id(), e.id));
    }
  }

  protected move(index: number, delta: number): void {
    const list = this.entries();
    const target = index + delta;
    if (target < 0 || target >= list.length) {
      return;
    }
    const a = list[index];
    const b = list[target];
    if (!a.id || !b.id) {
      return;
    }
    const aPos = a.position ?? index;
    const bPos = b.position ?? target;
    const inputA: PlanningMealPlanEntryInput = { recipeId: a.recipeId, label: a.label, position: bPos };
    const inputB: PlanningMealPlanEntryInput = { recipeId: b.recipeId, label: b.label, position: aPos };
    this.api.updateMealPlanEntry(this.id(), a.id, inputA).subscribe({
      next: () =>
        this.api.updateMealPlanEntry(this.id(), b.id!, inputB).subscribe({
          next: (detail) => this.plan.set(detail),
          error: (err: ApiError) => this.error(err),
        }),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openShare(): void {
    this.shareOpen.set(true);
    this.api.listMealPlanShares(this.id()).subscribe((s) => this.shares.set(s));
  }

  protected doShare(req: ShareRequest): void {
    this.sharing.set(true);
    this.api.shareMealPlan(this.id(), { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        this.toast('share.shared');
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

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('mealPlans.deleteConfirmHeader'),
      message: this.translate.instant('mealPlans.deleteConfirm'),
      icon: 'pi pi-exclamation-triangle',
      acceptButtonStyleClass: 'p-button-danger',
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
        this.loading.set(false);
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
