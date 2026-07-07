import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Skeleton } from 'primeng/skeleton';

/**
 * Loading placeholder for the recipe detail page (owned and shared variants):
 * back link, title, meta chips, image gallery and the ingredients/steps columns.
 */
@Component({
  selector: 'app-recipe-detail-skeleton',
  imports: [Skeleton],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-detail-skeleton.component.html',
})
export class RecipeDetailSkeletonComponent {}
