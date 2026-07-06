import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { ProgressSpinner } from 'primeng/progressspinner';

import { RecipeCollectionsService, RecipesSharedCollection } from '@core/api';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';

@Component({
  selector: 'app-shared-collections-list',
  imports: [RouterLink, TranslatePipe, ProgressSpinner, OwnerBadgeComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-6">
      <a routerLink="/app/collections" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
        <i class="pi pi-arrow-left text-xs"></i>{{ 'collections.title' | translate }}
      </a>
      <header class="flex flex-col gap-1">
        <h1 class="text-xl font-semibold tracking-tight m-0">{{ 'shared.collections.title' | translate }}</h1>
        <p class="text-sm text-surface-500 dark:text-surface-400 m-0">{{ 'shared.collections.subtitle' | translate }}</p>
      </header>

      @if (loading()) {
        <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
      } @else if (collections().length === 0) {
        <div class="rounded-xl border border-dashed border-surface-300 dark:border-surface-700 py-16 text-center text-surface-500">{{ 'shared.collections.empty' | translate }}</div>
      } @else {
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          @for (c of collections(); track c.id) {
            <button type="button" (click)="open(c)" class="flex flex-col text-left gap-2 rounded-xl border border-surface-200 dark:border-surface-800 p-5 hover:border-primary-300 dark:hover:border-primary-500/40 transition-colors">
              <div class="flex items-center gap-2">
                <i class="pi pi-folder text-primary-500"></i>
                <h3 class="text-sm font-semibold m-0">{{ c.name }}</h3>
              </div>
              <span class="text-xs text-surface-400">{{ 'collections.recipeCount' | translate: { count: c.recipeCount ?? 0 } }}</span>
              <app-owner-badge [ownerEmail]="c.ownerEmail" [ownerName]="c.ownerName" [permission]="c.permission" />
            </button>
          }
        </div>
      }
    </div>
  `,
})
export class SharedCollectionsListComponent implements OnInit {
  private readonly api = inject(RecipeCollectionsService);
  private readonly router = inject(Router);

  protected readonly collections = signal<RecipesSharedCollection[]>([]);
  protected readonly loading = signal(false);

  ngOnInit(): void {
    this.loading.set(true);
    this.api.listSharedCollections().subscribe({
      next: (c) => {
        this.collections.set(c);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  protected open(c: RecipesSharedCollection): void {
    if (c.id) {
      void this.router.navigate(['/app/shared/collections', c.id]);
    }
  }
}
