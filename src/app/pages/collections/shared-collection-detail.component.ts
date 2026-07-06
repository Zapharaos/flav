import { ChangeDetectionStrategy, Component, inject, input, OnInit, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { ProgressSpinner } from 'primeng/progressspinner';

import { HandlersSharedCollectionResponse } from '@core/api';
import { RecipeFacade } from '@core/recipes';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';
import { RecipeCardComponent } from '../recipes/recipe-card.component';

@Component({
  selector: 'app-shared-collection-detail',
  imports: [RouterLink, TranslatePipe, ProgressSpinner, OwnerBadgeComponent, RecipeCardComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (loading()) {
      <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
    } @else if (collection(); as c) {
      <div class="flex flex-col gap-6">
        <a routerLink="/app/shared/collections" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
          <i class="pi pi-arrow-left text-xs"></i>{{ 'shared.collections.title' | translate }}
        </a>
        <header class="flex flex-col gap-2">
          <h1 class="text-2xl font-semibold tracking-tight m-0">{{ c.name }}</h1>
          @if (c.description) { <p class="text-surface-500 dark:text-surface-400 m-0">{{ c.description }}</p> }
          <app-owner-badge [ownerEmail]="c.ownerEmail" [ownerName]="c.ownerName" [permission]="c.permission" />
        </header>

        @if ((c.recipes ?? []).length === 0) {
          <div class="rounded-xl border border-dashed border-surface-300 dark:border-surface-700 py-16 text-center text-surface-500">{{ 'collections.emptyRecipes' | translate }}</div>
        } @else {
          <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            @for (r of c.recipes ?? []; track r.id) {
              <app-recipe-card [recipe]="r" />
            }
          </div>
        }
      </div>
    }
  `,
})
export class SharedCollectionDetailComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);

  readonly id = input.required<string>();

  protected readonly collection = signal<HandlersSharedCollectionResponse | null>(null);
  protected readonly loading = signal(false);

  ngOnInit(): void {
    this.loading.set(true);
    this.facade.sharedCollection(this.id(), { limit: 200 }).subscribe({
      next: (c) => {
        this.collection.set(c);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }
}
