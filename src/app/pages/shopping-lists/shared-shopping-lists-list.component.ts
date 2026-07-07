import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { PlanningSharedShoppingList, ShoppingListsService } from '@core/api';
import { CardSkeletonComponent } from '@shared/components/card-skeleton/card-skeleton.component';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';

@Component({
  selector: 'app-shared-shopping-lists-list',
  imports: [RouterLink, TranslatePipe, CardSkeletonComponent, OwnerBadgeComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shared-shopping-lists-list.component.html',
})
export class SharedShoppingListsListComponent implements OnInit {
  private readonly api = inject(ShoppingListsService);
  private readonly router = inject(Router);

  protected readonly lists = signal<PlanningSharedShoppingList[]>([]);
  protected readonly loading = signal(false);

  ngOnInit(): void {
    this.loading.set(true);
    this.api.listSharedShoppingLists().subscribe({
      next: (l) => {
        this.lists.set(l);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  protected open(l: PlanningSharedShoppingList): void {
    if (l.id) {
      void this.router.navigate(['/app/shopping-lists', l.id]);
    }
  }
}
