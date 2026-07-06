import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { ProgressSpinner } from 'primeng/progressspinner';

import { MealPlansService, PlanningSharedMealPlan } from '@core/api';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';

@Component({
  selector: 'app-shared-meal-plans-list',
  imports: [RouterLink, TranslatePipe, ProgressSpinner, OwnerBadgeComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-6">
      <a routerLink="/app/meal-plans" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
        <i class="pi pi-arrow-left text-xs"></i>{{ 'mealPlans.title' | translate }}
      </a>
      <header class="flex flex-col gap-1">
        <h1 class="text-xl font-semibold tracking-tight m-0">{{ 'shared.mealPlans.title' | translate }}</h1>
        <p class="text-sm text-surface-500 dark:text-surface-400 m-0">{{ 'shared.mealPlans.subtitle' | translate }}</p>
      </header>

      @if (loading()) {
        <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
      } @else if (plans().length === 0) {
        <div class="rounded-xl border border-dashed border-surface-300 dark:border-surface-700 py-16 text-center text-surface-500">{{ 'shared.mealPlans.empty' | translate }}</div>
      } @else {
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          @for (p of plans(); track p.id) {
            <button type="button" (click)="open(p)" class="flex flex-col text-left gap-2 rounded-xl border border-surface-200 dark:border-surface-800 p-5 hover:border-primary-300 dark:hover:border-primary-500/40 transition-colors">
              <div class="flex items-center gap-2">
                <i class="pi pi-calendar text-primary-500"></i>
                <h3 class="text-sm font-semibold m-0">{{ p.name }}</h3>
              </div>
              <span class="text-xs text-surface-400">{{ 'mealPlans.entryCount' | translate: { count: p.entryCount ?? 0 } }}</span>
              <app-owner-badge [ownerEmail]="p.ownerEmail" [ownerName]="p.ownerName" [permission]="p.permission" />
            </button>
          }
        </div>
      }
    </div>
  `,
})
export class SharedMealPlansListComponent implements OnInit {
  private readonly api = inject(MealPlansService);
  private readonly router = inject(Router);

  protected readonly plans = signal<PlanningSharedMealPlan[]>([]);
  protected readonly loading = signal(false);

  ngOnInit(): void {
    this.loading.set(true);
    this.api.listSharedMealPlans().subscribe({
      next: (p) => {
        this.plans.set(p);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  protected open(p: PlanningSharedMealPlan): void {
    if (p.id) {
      void this.router.navigate(['/app/meal-plans', p.id]);
    }
  }
}
