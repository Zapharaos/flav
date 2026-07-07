import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { RecipeCollectionsService, RecipesSharedCollection } from '@core/api';
import { CardSkeletonComponent } from '@shared/components/card-skeleton/card-skeleton.component';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';

@Component({
  selector: 'app-shared-collections-list',
  imports: [RouterLink, TranslatePipe, CardSkeletonComponent, OwnerBadgeComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shared-collections-list.component.html',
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
