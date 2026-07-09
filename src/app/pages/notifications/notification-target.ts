import { NotificationsNotification } from '@core/api';

/** Router link (commands array) for the resource a notification points at. */
export function notificationLink(n: NotificationsNotification): unknown[] | null {
  switch (n.type) {
    case 'recipe_shared':
      return n.recipeId ? ['/app/recipes', n.recipeId] : ['/app/recipes'];
    case 'notebook_shared':
      return ['/app/recipes'];
    case 'collection_shared':
      return n.collectionId ? ['/app/collections', n.collectionId] : ['/app/collections'];
    case 'meal_plan_shared':
      return n.mealPlanId ? ['/app/meal-plans', n.mealPlanId] : ['/app/meal-plans'];
    case 'shopping_list_shared':
      return n.shoppingListId ? ['/app/shopping-lists', n.shoppingListId] : ['/app/shopping-lists'];
    case 'family_invited':
      return ['/app/profile/family'];
    default:
      return null;
  }
}

/** Resolved resource label shown in the notification row. */
export function notificationResource(n: NotificationsNotification): string {
  return (
    n.recipeTitle ||
    n.collectionName ||
    n.mealPlanName ||
    n.shoppingListName ||
    n.familyGroupName ||
    ''
  );
}
