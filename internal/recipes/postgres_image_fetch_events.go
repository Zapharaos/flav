package recipes

import (
	"fmt"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

var imageFetchEventFields = []string{
	"id", "entry_kind", "entry_id", "entry_name", "status", "error",
	"source_page_url", "source_image_url", "image_id", "duration_ms",
	"trigger", "triggered_by", "created_at",
}

// RecordImageFetchEvent appends one attempt to the image-autofetch log. Best-effort:
// callers treat a failure to record as non-fatal (the fetch itself already ran).
func (r *PostgresRepository) RecordImageFetchEvent(ev ImageFetchEvent) error {
	if ev.ID == uuid.Nil {
		ev.ID = uuid.New()
	}
	_, err := r.conn.Exec(
		`INSERT INTO `+imageFetchEventTbl+`
		 (id, entry_kind, entry_id, entry_name, status, error,
		  source_page_url, source_image_url, image_id, duration_ms, trigger, triggered_by)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		ev.ID, ev.EntryKind, ev.EntryID, ev.EntryName, ev.Status, ev.Error,
		ev.SourcePageURL, ev.SourceImageURL, ev.ImageID, ev.DurationMs, ev.Trigger, ev.TriggeredBy,
	)
	return err
}

// ListImageFetchEvents returns a filtered, most-recent-first, paginated page of the
// image-autofetch log together with the total match count.
func (r *PostgresRepository) ListImageFetchEvents(f ImageFetchEventFilter) (ImageFetchEventPage, error) {
	f.Normalize()

	where := "WHERE 1=1"
	args := []interface{}{}
	add := func(cond string, val interface{}) {
		args = append(args, val)
		where += fmt.Sprintf(" AND "+cond, len(args))
	}
	if f.EntryKind != "" {
		add("entry_kind = $%d", f.EntryKind)
	}
	if f.EntryID != nil {
		add("entry_id = $%d", *f.EntryID)
	}
	if f.Trigger != "" {
		add("trigger = $%d", f.Trigger)
	}
	if len(f.Statuses) > 0 {
		args = append(args, pq.Array(f.Statuses))
		where += fmt.Sprintf(" AND status = ANY($%d)", len(args))
	}
	if f.From != nil {
		add("created_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("created_at <= $%d", *f.To)
	}

	var total int64
	if err := r.conn.QueryRow(
		"SELECT COUNT(*) FROM "+imageFetchEventTbl+" "+where, args...,
	).Scan(&total); err != nil {
		return ImageFetchEventPage{}, err
	}

	q := fmt.Sprintf(
		"SELECT %s FROM %s %s ORDER BY created_at DESC LIMIT %d OFFSET %d",
		strings.Join(imageFetchEventFields, ", "), imageFetchEventTbl, where,
		f.PageSize, (f.Page-1)*f.PageSize,
	)
	rows, err := r.conn.Query(q, args...)
	if err != nil {
		return ImageFetchEventPage{}, err
	}
	defer rows.Close()

	items, err := dbutils.ScanAllStruct[ImageFetchEvent](rows)
	if err != nil {
		return ImageFetchEventPage{}, err
	}
	return ImageFetchEventPage{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}
