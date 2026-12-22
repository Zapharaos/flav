package planning

// ArchiveDoneShoppingListsSQL and ArchivePastMealPlansSQL close what is over, so nobody has to:
// a list with every item checked and nothing changed for a day, and a plan whose last meal is a
// week old and that has no meal left to date. The owner can reopen both. Reopening sets
// updated_at, which gives a day or a week more. The janitor of internal/app runs them.
const (
	ArchiveDoneShoppingListsSQL = `
		UPDATE ` + shoppingListTable + ` sl SET archived_at = now()
		WHERE sl.archived_at IS NULL
		  AND sl.updated_at < now() - INTERVAL '1 day'
		  AND EXISTS (SELECT 1 FROM ` + shoppingItemTable + ` it WHERE it.shopping_list_id = sl.id)
		  AND NOT EXISTS (
		      SELECT 1 FROM ` + shoppingItemTable + ` it
		      WHERE it.shopping_list_id = sl.id
		        AND (NOT it.checked OR it.updated_at > now() - INTERVAL '1 day'))`

	ArchivePastMealPlansSQL = `
		UPDATE ` + mealPlanTable + ` mp SET archived_at = now()
		WHERE mp.archived_at IS NULL
		  AND mp.updated_at < now() - INTERVAL '7 days'
		  AND EXISTS (SELECT 1 FROM ` + mealPlanEntryTable + ` e WHERE e.meal_plan_id = mp.id)
		  AND NOT EXISTS (
		      SELECT 1 FROM ` + mealPlanEntryTable + ` e
		      WHERE e.meal_plan_id = mp.id
		        AND ((e.scheduled_at IS NULL AND NOT e.cooked)
		             OR e.scheduled_at > now() - INTERVAL '7 days'
		             OR e.updated_at > now() - INTERVAL '7 days'))`
)
