export interface NavItem {
  path: string;
  icon: string;
  labelKey: string;
  /** Shorter label used in the mobile bottom tab bar. Falls back to labelKey. */
  shortLabelKey?: string;
  adminOnly?: boolean;
}

export interface NavGroup {
  id: string;
  /** Omitted for the pinned group: no heading, never collapses. */
  labelKey?: string;
  items: readonly NavItem[];
}

/** Primary app features, grouped by domain (top of the sidebar). */
export const MAIN_GROUPS: readonly NavGroup[] = [
  {
    id: 'home',
    items: [
      {
        path: '/app/dashboard',
        icon: 'pi pi-home',
        labelKey: 'nav.dashboard',
        shortLabelKey: 'nav.short.dashboard',
      },
    ],
  },
  {
    id: 'recipes',
    labelKey: 'nav.group.recipes',
    items: [
      {
        path: '/app/recipes',
        icon: 'pi pi-book',
        labelKey: 'nav.recipes',
        shortLabelKey: 'nav.short.recipes',
      },
      {
        path: '/app/favorites',
        icon: 'pi pi-star',
        labelKey: 'nav.favorites',
      },
      { path: '/app/collections', icon: 'pi pi-folder', labelKey: 'nav.collections' },
      { path: '/app/references', icon: 'pi pi-tags', labelKey: 'nav.references' },
    ],
  },
  {
    id: 'planning',
    labelKey: 'nav.group.planning',
    items: [
      {
        path: '/app/wishes',
        icon: 'pi pi-heart',
        labelKey: 'nav.wishes',
      },
      {
        path: '/app/meal-plans',
        icon: 'pi pi-calendar',
        labelKey: 'nav.mealPlans',
        shortLabelKey: 'nav.short.mealPlans',
      },
      {
        path: '/app/shopping-lists',
        icon: 'pi pi-shopping-cart',
        labelKey: 'nav.shoppingLists',
        shortLabelKey: 'nav.short.shoppingLists',
      },
    ],
  },
  {
    id: 'family',
    labelKey: 'nav.group.family',
    items: [
      { path: '/app/family', icon: 'pi pi-users', labelKey: 'nav.family' },
      { path: '/app/sharing', icon: 'pi pi-share-alt', labelKey: 'nav.sharing' },
    ],
  },
];

/** First bottom link, carrying the unread badge. */
export const NOTIFICATIONS_NAV: NavItem = {
  path: '/app/notifications',
  icon: 'pi pi-bell',
  labelKey: 'nav.notifications',
};

/** Administration & settings, pinned just above the profile footer. */
export const BOTTOM_NAV: readonly NavItem[] = [
  { path: '/admin', icon: 'pi pi-shield', labelKey: 'nav.admin', adminOnly: true },
  { path: '/app/settings', icon: 'pi pi-cog', labelKey: 'nav.settings' },
  { path: '/app/help', icon: 'pi pi-question-circle', labelKey: 'nav.help' },
];

/**
 * The four features surfaced directly in the mobile bottom tab bar. Everything
 * else is reachable through its "More" menu. Paths must exist in MAIN_GROUPS.
 */
export const MOBILE_PRIMARY_PATHS: readonly string[] = [
  '/app/dashboard',
  '/app/recipes',
  '/app/meal-plans',
  '/app/shopping-lists',
];
