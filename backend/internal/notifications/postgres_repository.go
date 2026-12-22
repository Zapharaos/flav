package notifications

import (
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const table = "notifications"

// Default and maximum page sizes for the notifications list.
const (
	DefaultLimit = 25
	MaxLimit     = 100
)

// PostgresRepository implements Repository against a PostgreSQL database.
type PostgresRepository struct {
	conn *sqlx.DB
}

// NewPostgresRepository returns a new instance of PostgresRepository.
func NewPostgresRepository(dbClient *sqlx.DB) Repository {
	return &PostgresRepository{conn: dbClient}
}

// selectColumns is the read projection: the stored columns plus the joined,
// COALESCE'd display fields (actor identity, resource labels). COALESCE keeps NULLs
// from LEFT JOINs out of the non-nullable string scan targets.
const selectColumns = `n.id, n.user_id, n.type, n.actor_id, n.recipe_id, n.collection_id,
	n.meal_plan_id, n.shopping_list_id, n.family_group_id, n.family_invitation_id,
	n.permission, n.read_at, n.created_at,
	COALESCE(au.email, '')                                   AS actor_email,
	COALESCE(au.first_name || ' ' || au.last_name, '')       AS actor_name,
	COALESCE(rc.title, '')                                   AS recipe_title,
	COALESCE(col.name, '')                                   AS collection_name,
	COALESCE(mp.name, '')                                    AS meal_plan_name,
	COALESCE(sl.name, '')                                    AS shopping_list_name,
	COALESCE(fg.name, '')                                    AS family_group_name`

// fromJoins is the shared FROM/JOIN clause resolving the display fields. The label
// tables are referenced read-only; the notification's own FKs keep them consistent.
// A draft's title stays blank: drafts are private to their owner, even once shared.
const fromJoins = ` FROM ` + table + ` n
	LEFT JOIN users au               ON au.id  = n.actor_id
	LEFT JOIN recipes rc             ON rc.id  = n.recipe_id AND rc.status <> 'draft'
	LEFT JOIN recipe_collections col ON col.id = n.collection_id
	LEFT JOIN meal_plans mp          ON mp.id  = n.meal_plan_id
	LEFT JOIN shopping_lists sl      ON sl.id  = n.shopping_list_id
	LEFT JOIN family_groups fg       ON fg.id  = n.family_group_id`

// Create inserts a notification and returns its id.
func (r *PostgresRepository) Create(n Notification) (uuid.UUID, error) {
	id := uuid.New()
	_, err := r.conn.Exec(
		`INSERT INTO `+table+`
		 (id, user_id, type, actor_id, recipe_id, collection_id, meal_plan_id, shopping_list_id,
		  family_group_id, family_invitation_id, permission, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, n.UserID, n.Type, n.ActorID, n.RecipeID, n.CollectionID, n.MealPlanID, n.ShoppingListID,
		n.FamilyGroupID, n.FamilyInvitationID, n.Permission, utils.GetNowTZ(),
	)
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// List returns a page of the user's notifications plus the total and unread counts.
func (r *PostgresRepository) List(userID uuid.UUID, onlyUnread bool, limit, offset uint64) (ListResult, error) {
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}

	var total, unread int64
	if err := r.conn.QueryRow(
		`SELECT
		   count(*),
		   count(*) FILTER (WHERE read_at IS NULL)
		 FROM `+table+` WHERE user_id = $1`,
		userID,
	).Scan(&total, &unread); err != nil {
		return ListResult{}, err
	}

	query := `SELECT ` + selectColumns + fromJoins + ` WHERE n.user_id = $1`
	if onlyUnread {
		query += ` AND n.read_at IS NULL`
	}
	query += ` ORDER BY n.created_at DESC LIMIT $2 OFFSET $3`

	rows, err := r.conn.Queryx(query, userID, limit, offset)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()

	items := make([]Notification, 0)
	for rows.Next() {
		var n Notification
		if err := rows.StructScan(&n); err != nil {
			return ListResult{}, err
		}
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Items:  items,
		Total:  total,
		Unread: unread,
		Limit:  limit,
		Offset: offset,
	}, nil
}

// CountUnread returns the number of unread notifications for the user.
func (r *PostgresRepository) CountUnread(userID uuid.UUID) (int64, error) {
	var count int64
	err := r.conn.QueryRow(
		`SELECT count(*) FROM `+table+` WHERE user_id = $1 AND read_at IS NULL`, userID,
	).Scan(&count)
	return count, err
}

// MarkRead marks one notification read (idempotent for an already-read one).
func (r *PostgresRepository) MarkRead(userID, id uuid.UUID) error {
	result, err := r.conn.Exec(
		`UPDATE `+table+` SET read_at = COALESCE(read_at, $1)
		 WHERE id = $2 AND user_id = $3`,
		utils.GetNowTZ(), id, userID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAllRead marks every unread notification of the user read.
func (r *PostgresRepository) MarkAllRead(userID uuid.UUID) error {
	_, err := r.conn.Exec(
		`UPDATE `+table+` SET read_at = $1 WHERE user_id = $2 AND read_at IS NULL`,
		utils.GetNowTZ(), userID,
	)
	return err
}

// Delete removes a notification owned by the user.
func (r *PostgresRepository) Delete(userID, id uuid.UUID) error {
	result, err := r.conn.Exec(
		`DELETE FROM `+table+` WHERE id = $1 AND user_id = $2`, id, userID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
