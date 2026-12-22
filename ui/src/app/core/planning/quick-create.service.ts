import { inject, Injectable } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';
import { Observable, switchMap } from 'rxjs';

import {
  MealPlansService,
  PlanningMealPlan,
  PlanningShoppingList,
  ShoppingListsService,
} from '@core/api';
import { LanguageService } from '@core/i18n/language.service';

/**
 * Creates a shopping list or a menu in one tap: named after today, shared with the user's
 * families (the server's default). Both can be changed later on its page.
 */
@Injectable({ providedIn: 'root' })
export class QuickCreateService {
  private readonly lists = inject(ShoppingListsService);
  private readonly plans = inject(MealPlansService);
  private readonly translate = inject(TranslateService);
  private readonly language = inject(LanguageService);

  list(): Observable<PlanningShoppingList> {
    return this.lists
      .listShoppingLists(false, 'mine')
      .pipe(
        switchMap((taken) =>
          this.lists.createShoppingList({ name: this.freeName('shoppingLists.defaultName', taken) }),
        ),
      );
  }

  plan(): Observable<PlanningMealPlan> {
    return this.plans
      .listMealPlans(false, 'mine')
      .pipe(
        switchMap((taken) =>
          this.plans.createMealPlan({ name: this.freeName('mealPlans.defaultName', taken) }),
        ),
      );
  }

  /** Two active lists of a user cannot have the same name. */
  private freeName(key: string, taken: { name?: string }[]): string {
    const date = new Date().toLocaleDateString(this.language.current(), {
      day: 'numeric',
      month: 'long',
    });
    const base: string = this.translate.instant(key, { date });
    const names = new Set(taken.map((t) => t.name?.toLowerCase()));
    let name = base;
    for (let n = 2; names.has(name.toLowerCase()); n++) {
      name = `${base} (${n})`;
    }
    return name;
  }
}
