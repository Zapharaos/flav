import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Skeleton } from 'primeng/skeleton';

/**
 * Loading placeholder mirroring {@link RecipeCardComponent}: a 4/3 cover area,
 * a title line and a row of chips. Drop one per grid cell while recipes load so
 * the layout settles without a content shift.
 */
@Component({
  selector: 'app-recipe-card-skeleton',
  imports: [Skeleton],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-card-skeleton.component.html',
})
export class RecipeCardSkeletonComponent {}
