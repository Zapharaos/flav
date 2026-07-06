import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { InputNumber } from 'primeng/inputnumber';
import { Checkbox } from 'primeng/checkbox';
import { ProgressSpinner } from 'primeng/progressspinner';

import {
  MealPlansService,
  PlanningMealPlan,
  PlanningShoppingListDetail,
  PlanningShoppingListItem,
  PlanningShoppingListShare,
  RecipesRecipeWithRelations,
  ShoppingListsService,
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
  selector: 'app-shopping-list-detail',
  imports: [
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    InputNumber,
    Checkbox,
    ProgressSpinner,
    OwnerBadgeComponent,
    SharePanelComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (loading()) {
      <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
    } @else if (list(); as l) {
      <div class="flex flex-col gap-6">
        <a routerLink="/app/shopping-lists" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
          <i class="pi pi-arrow-left text-xs"></i>{{ 'shoppingLists.title' | translate }}
        </a>

        <header class="flex flex-wrap items-start justify-between gap-3">
          <div class="flex flex-col gap-2">
            <h1 class="text-2xl font-semibold tracking-tight m-0">{{ l.name }}</h1>
            @if (l.description) { <p class="text-surface-500 dark:text-surface-400 m-0">{{ l.description }}</p> }
            @if (!owner()) {
              <app-owner-badge [ownerEmail]="l.ownerEmail" [ownerName]="l.ownerName" [permission]="l.permission" />
            }
          </div>
          <div class="flex items-center gap-2">
            @if (editable()) {
              <p-button size="small" severity="secondary" icon="pi pi-book" [label]="'shoppingLists.fromRecipe' | translate" (onClick)="openRecipePicker()" />
              <p-button size="small" severity="secondary" icon="pi pi-calendar" [label]="'shoppingLists.fromMealPlan' | translate" (onClick)="openMealPlanPicker()" />
            }
            @if (owner()) {
              <p-button size="small" severity="secondary" icon="pi pi-share-alt" [label]="'share.title' | translate" (onClick)="openShare()" />
              <p-button size="small" severity="danger" [text]="true" icon="pi pi-trash" (onClick)="confirmDelete()" />
            }
          </div>
        </header>

        <!-- add item -->
        @if (editable()) {
          <div class="rounded-xl border border-surface-200 dark:border-surface-800 p-4 flex flex-wrap items-end gap-2">
            <div class="flex flex-col gap-1.5 flex-1 min-w-[10rem]">
              <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'shoppingLists.itemName' | translate }}</label>
              <input pInputText [(ngModel)]="newName" class="w-full" (keydown.enter)="addItem()" />
            </div>
            <div class="flex flex-col gap-1.5">
              <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'shoppingLists.qty' | translate }}</label>
              <p-inputnumber [(ngModel)]="newQty" styleClass="w-24" [inputStyleClass]="'w-full'" />
            </div>
            <div class="flex flex-col gap-1.5">
              <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'shoppingLists.unit' | translate }}</label>
              <input pInputText [(ngModel)]="newUnit" class="w-24" />
            </div>
            <p-button size="small" icon="pi pi-plus" [label]="'shoppingLists.add' | translate" [disabled]="!newName.trim()" (onClick)="addItem()" />
          </div>
        }

        <!-- checklist -->
        <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800 rounded-xl border border-surface-200 dark:border-surface-800">
          @for (it of items(); track it.id) {
            <li class="flex items-center gap-3 p-3">
              <p-checkbox [ngModel]="it.checked" [binary]="true" [disabled]="!editable()" (onChange)="toggle(it)" />
              <span class="flex-1 text-sm" [class.line-through]="it.checked" [class.text-surface-400]="it.checked">
                @if (it.quantity) { <strong>{{ it.quantity }}</strong> } {{ it.unit }} {{ it.name }}
              </span>
              @if (editable()) {
                <p-button size="small" [text]="true" severity="danger" icon="pi pi-times" (onClick)="removeItem(it)" />
              }
            </li>
          } @empty {
            <li class="py-12 text-center text-sm text-surface-500">{{ 'shoppingLists.emptyItems' | translate }}</li>
          }
        </ul>
      </div>

      <!-- Recipe picker -->
      <p-dialog [visible]="recipePickerOpen()" (visibleChange)="recipePickerOpen.set($event)" [modal]="true" [style]="{ width: '30rem' }" [header]="'shoppingLists.fromRecipe' | translate">
        <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800 max-h-96 overflow-auto">
          @for (r of myRecipes(); track r.id) {
            <li class="flex items-center gap-3 py-2">
              <span class="flex-1 text-sm truncate">{{ r.title }}</span>
              <p-button size="small" [text]="true" icon="pi pi-plus" (onClick)="generateFromRecipe(r)" />
            </li>
          }
        </ul>
      </p-dialog>

      <!-- Meal plan picker -->
      <p-dialog [visible]="mealPlanPickerOpen()" (visibleChange)="mealPlanPickerOpen.set($event)" [modal]="true" [style]="{ width: '30rem' }" [header]="'shoppingLists.fromMealPlan' | translate">
        <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800 max-h-96 overflow-auto">
          @for (p of myMealPlans(); track p.id) {
            <li class="flex items-center gap-3 py-2">
              <span class="flex-1 text-sm truncate">{{ p.name }}</span>
              <p-button size="small" [text]="true" icon="pi pi-plus" (onClick)="generateFromMealPlan(p)" />
            </li>
          }
        </ul>
      </p-dialog>

      <!-- Share -->
      <p-dialog [visible]="shareOpen()" (visibleChange)="shareOpen.set($event)" [modal]="true" [style]="{ width: '30rem' }" [header]="'share.title' | translate">
        <p class="text-sm text-surface-500 dark:text-surface-400 mt-0 mb-4">{{ 'shoppingLists.shareHint' | translate }}</p>
        <app-share-panel [shares]="shareEntries()" [saving]="sharing()" (add)="doShare($event)" (remove)="doUnshare($event)" />
      </p-dialog>
    }
  `,
})
export class ShoppingListDetailComponent implements OnInit {
  private readonly api = inject(ShoppingListsService);
  private readonly mealPlansApi = inject(MealPlansService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly id = input.required<string>();

  protected readonly list = signal<PlanningShoppingListDetail | null>(null);
  protected readonly loading = signal(false);
  protected readonly myRecipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly myMealPlans = signal<PlanningMealPlan[]>([]);
  protected readonly recipePickerOpen = signal(false);
  protected readonly mealPlanPickerOpen = signal(false);
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<PlanningShoppingListShare[]>([]);
  protected newName = '';
  protected newQty: number | null = null;
  protected newUnit = '';

  protected readonly owner = computed(() => isOwner(this.list()?.permission));
  protected readonly editable = computed(() => canEdit(this.list()?.permission));
  protected readonly items = computed(() =>
    [...(this.list()?.items ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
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
  }

  protected toggle(it: PlanningShoppingListItem): void {
    if (!it.id || !this.editable()) {
      return;
    }
    // Optimistic flip, reconciled with the server's refreshed detail.
    const detail = this.list();
    if (detail) {
      this.list.set({
        ...detail,
        items: (detail.items ?? []).map((x) => (x.id === it.id ? { ...x, checked: !x.checked } : x)),
      });
    }
    this.api.updateShoppingListItem(this.id(), it.id, { checked: !it.checked }).subscribe({
      next: (d) => this.list.set(d),
      error: (err: ApiError) => {
        this.error(err);
        this.load();
      },
    });
  }

  protected addItem(): void {
    const name = this.newName.trim();
    if (!name) {
      return;
    }
    this.api
      .addShoppingListItem(this.id(), {
        name,
        quantity: this.newQty ?? undefined,
        unit: this.newUnit || undefined,
        position: this.items().length,
      })
      .subscribe({
        next: (d) => {
          this.list.set(d);
          this.newName = '';
          this.newQty = null;
          this.newUnit = '';
        },
        error: (err: ApiError) => this.error(err),
      });
  }

  protected removeItem(it: PlanningShoppingListItem): void {
    if (!it.id) {
      return;
    }
    this.api.removeShoppingListItem(this.id(), it.id).subscribe({
      next: (d) => this.list.set(d),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openRecipePicker(): void {
    this.recipePickerOpen.set(true);
    this.facade.list({ limit: 200, sortBy: 'title', sortDir: 'asc' }).subscribe((res) =>
      this.myRecipes.set(res.items ?? []),
    );
  }

  protected generateFromRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    this.api.addShoppingListItemsFromRecipe(this.id(), r.id).subscribe({
      next: (d) => {
        this.list.set(d);
        this.recipePickerOpen.set(false);
        this.toast('shoppingLists.generated');
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openMealPlanPicker(): void {
    this.mealPlanPickerOpen.set(true);
    this.mealPlansApi.listMealPlans().subscribe((p) => this.myMealPlans.set(p));
  }

  protected generateFromMealPlan(p: PlanningMealPlan): void {
    if (!p.id) {
      return;
    }
    this.api.addShoppingListItemsFromMealPlan(this.id(), p.id).subscribe({
      next: (d) => {
        this.list.set(d);
        this.mealPlanPickerOpen.set(false);
        this.toast('shoppingLists.generated');
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openShare(): void {
    this.shareOpen.set(true);
    this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
  }

  protected doShare(req: ShareRequest): void {
    this.sharing.set(true);
    this.api.shareShoppingList(this.id(), { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        this.toast('share.shared');
        this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => {
        this.sharing.set(false);
        this.error(err);
      },
    });
  }

  protected doUnshare(userId: string): void {
    this.api.unshareShoppingList(this.id(), userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('shoppingLists.deleteConfirmHeader'),
      message: this.translate.instant('shoppingLists.deleteConfirm'),
      icon: 'pi pi-exclamation-triangle',
      acceptButtonStyleClass: 'p-button-danger',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteShoppingList(this.id()).subscribe({
          next: () => {
            this.toast('shoppingLists.deleted');
            void this.router.navigate(['/app/shopping-lists']);
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  private load(): void {
    this.loading.set(true);
    this.api.getShoppingList(this.id()).subscribe({
      next: (l) => {
        this.list.set(l);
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
