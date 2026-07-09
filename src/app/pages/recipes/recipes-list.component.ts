import { ChangeDetectionStrategy, Component, inject, input, OnInit, signal } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { Observable } from 'rxjs';

import { RecipesListResult, RecipesRecipeWithRelations } from '@core/api';
import { RecipeFacade, RecipeQuery } from '@core/recipes';
import { SourceFilterValue } from '@shared/components/source-filter/source-filter.component';
import { NotebookShareButtonComponent } from './notebook-share-button.component';
import { RecipeListingComponent } from './recipe-listing.component';

@Component({
  selector: 'app-recipes-list',
  imports: [RouterLink, TranslatePipe, ButtonModule, NotebookShareButtonComponent, RecipeListingComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipes-list.component.html',
})
export class RecipesListComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  /** When true, the page shows the "My favorites" listing (bound from route data). */
  readonly favorites = input(false);

  /** Origin filter seeded from a ?source= query param (e.g. from the dashboard tiles). */
  protected readonly initialSource = signal<SourceFilterValue[]>([]);

  /**
   * Fetcher passed to the shared listing: the favorites feed (client-side origin
   * filter) or the unified accessible feed (server-side origin filter).
   */
  protected readonly fetchRecipes = (q: RecipeQuery): Observable<RecipesListResult> =>
    this.favorites() ? this.facade.favorites(q) : this.facade.accessible(q);

  ngOnInit(): void {
    const src = this.route.snapshot.queryParamMap.get('source');
    if (src) {
      const valid = src
        .split(',')
        .filter((s): s is SourceFilterValue => s === 'mine' || s === 'family' || s === 'shared');
      if (valid.length) {
        this.initialSource.set(valid);
      }
    }
  }

  protected open(r: RecipesRecipeWithRelations): void {
    if (r.id) {
      void this.router.navigate(['/app/recipes', r.id]);
    }
  }
}
