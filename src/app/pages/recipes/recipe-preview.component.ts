import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { Location } from '@angular/common';
import { RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { Observable } from 'rxjs';
import { ButtonModule } from 'primeng/button';

import { RecipesRecipeImage, RecipesRecipeWithRelations, RecipesService } from '@core/api';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { VocabService } from '@shared/vocab/vocab.service';
import { RecipeDetailSkeletonComponent } from './recipe-detail-skeleton.component';

@Component({
  selector: 'app-recipe-preview',
  imports: [
    RouterLink,
    TranslatePipe,
    ButtonModule,
    RecipeDetailSkeletonComponent,
    AuthImageComponent,
    LibraryThumbComponent,
    UserAvatarComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-preview.component.html',
})
export class RecipePreviewComponent implements OnInit {
  private readonly recipesApi = inject(RecipesService);
  private readonly location = inject(Location);
  protected readonly vocab = inject(VocabService);

  readonly id = input.required<string>();
  readonly servings = input<string>();

  protected readonly recipe = signal<RecipesRecipeWithRelations | null>(null);
  protected readonly loading = signal(false);

  protected readonly orderedSteps = computed(() =>
    [...(this.recipe()?.steps ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );

  protected readonly orderedUtensils = computed(() =>
    [...(this.recipe()?.utensils ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );

  ngOnInit(): void {
    const servingsNum = this.servings() ? Number(this.servings()) : undefined;
    this.loading.set(true);
    this.recipesApi.getRecipePreview(this.id(), servingsNum).subscribe({
      next: (r) => {
        this.recipe.set(r);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  protected goBack(): void {
    this.location.back();
  }

  protected imgLoader(recipeId: string, img: RecipesRecipeImage): (() => Observable<Blob>) | null {
    if (!img.id) {
      return null;
    }
    const imageId = img.id;
    return () => this.recipesApi.downloadRecipeImage(recipeId, imageId);
  }
}
