import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { MealPlansService, PlanningSharedMealPlan } from '@core/api';
import { CardSkeletonComponent } from '@shared/components/card-skeleton/card-skeleton.component';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';

@Component({
  selector: 'app-shared-meal-plans-list',
  imports: [RouterLink, TranslatePipe, CardSkeletonComponent, OwnerBadgeComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shared-meal-plans-list.component.html',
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
