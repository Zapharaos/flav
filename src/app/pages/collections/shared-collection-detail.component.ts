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
  templateUrl: './shared-collection-detail.component.html',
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
