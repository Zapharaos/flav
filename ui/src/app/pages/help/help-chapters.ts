export const HELP_BASE_ROUTE = '/app/help';

/**
 * Chapters of `docs/user-guide`, in reading order. The slug (URL and `help.chapters.*`
 * i18n key) is the file name without its number.
 */
export const HELP_CHAPTERS = [
  'README.md',
  '01-getting-started.md',
  '02-navigation.md',
  '03-dashboard.md',
  '04-recipes.md',
  '05-collections-favorites-references.md',
  '06-family-and-sharing.md',
  '07-meal-plans.md',
  '08-shopping-lists.md',
  '09-wishes.md',
  '10-profile-settings-notifications.md',
  '11-ai-assistant.md',
  '12-administration.md',
  '13-faq-troubleshooting.md',
].map((file) => ({
  file,
  slug: file === 'README.md' ? 'contents' : file.replace(/^\d+-|\.md$/g, ''),
}));

/**
 * Turns a link to another chapter file (`09-wishes.md`) into its in-app route. Heading
 * anchors are not supported: Angular's sanitizer strips `id` attributes.
 */
export function rewriteHelpLink(href: string): string {
  const chapter = HELP_CHAPTERS.find((c) => c.file === href);
  return chapter ? `${HELP_BASE_ROUTE}/${chapter.slug}` : href;
}
