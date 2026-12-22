import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Skeleton } from 'primeng/skeleton';

/**
 * Generic loading placeholder for the simple "icon + title + description + count"
 * cards used by the collections / meal-plans / shopping-lists grids (owned and
 * shared). Drop one per grid cell while the list loads.
 */
@Component({
  selector: 'app-card-skeleton',
  imports: [Skeleton],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './card-skeleton.component.html',
})
export class CardSkeletonComponent {}
