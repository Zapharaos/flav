export interface NavItem {
  path: string;
  icon: string;
  labelKey: string;
  /** Shorter label used in the mobile bottom tab bar. Falls back to labelKey. */
  shortLabelKey?: string;
  adminOnly?: boolean;
}

export interface NavGroup {
  labelKey: string;
  items: readonly NavItem[];
}

/** Primary app features, grouped by domain (top of the sidebar). */
export const MAIN_GROUPS: readonly NavGroup[] = [
  {
    labelKey: 'nav.group.home',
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
        shortLabelKey: 'nav.short.favorites',
      },
      { path: '/app/collections', icon: 'pi pi-folder', labelKey: 'nav.collections' },
      { path: '/app/references', icon: 'pi pi-tags', labelKey: 'nav.references' },
    ],
  },
  {
    labelKey: 'nav.group.planning',
    items: [
      {
        path: '/app/wishes',
        icon: 'pi pi-heart',
        labelKey: 'nav.wishes',
        shortLabelKey: 'nav.short.wishes',
      },
      { path: '/app/meal-plans', icon: 'pi pi-calendar', labelKey: 'nav.mealPlans' },
      {
        path: '/app/shopping-lists',
        icon: 'pi pi-shopping-cart',
        labelKey: 'nav.shoppingLists',
        shortLabelKey: 'nav.short.shoppingLists',
      },
    ],
  },
];

/** Administration & settings, pinned just above the profile footer. */
export const BOTTOM_NAV: readonly NavItem[] = [
  { path: '/admin', icon: 'pi pi-shield', labelKey: 'nav.admin', adminOnly: true },
  { path: '/app/settings', icon: 'pi pi-cog', labelKey: 'nav.settings' },
  { path: '/app/help', icon: 'pi pi-question-circle', labelKey: 'nav.help' },
];

/**
 * The four features surfaced directly in the mobile bottom tab bar. Everything
 * else is reachable through the "More" tab. Paths must exist in MAIN_GROUPS.
 */
export const MOBILE_PRIMARY_PATHS: readonly string[] = [
  '/app/dashboard',
  '/app/recipes',
  '/app/favorites',
  '/app/shopping-lists',
];
