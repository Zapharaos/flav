package recipes

import (
	"errors"

	"github.com/google/uuid"
)

// Bulk sharing lets an owner grant or revoke access to many recipes/collections and many
// recipients (users and/or family groups) in one call — the "act on my selection" half of the
// sharing-supervision screen. Each (entity, recipient) pair reuses the single-grant primitive,
// so ownership is enforced per entity exactly as elsewhere: an entity the caller does not own
// is silently skipped (counted in Skipped) rather than failing the whole batch. The caller
// must have validated that ownerID belongs to every familyID (as the per-entity handlers do).

// BulkShareResult reports how a bulk operation fared: Applied is the number of (entity,
// recipient) grants actually created or revoked, Skipped the number ignored because the entity
// was not owned by the caller (or, for shares, already existed at the same level).
type BulkShareResult struct {
	Applied int `json:"applied"`
	Skipped int `json:"skipped"`
}

// BulkShareRecipes grants userIDs and familyIDs access to every recipe in recipeIDs at the
// given permission (permission applies to user grants only; family grants are always read-only).
func (r *PostgresRepository) BulkShareRecipes(ownerID uuid.UUID, recipeIDs, userIDs, familyIDs []uuid.UUID, permission string) (BulkShareResult, error) {
	var res BulkShareResult
	for _, rid := range recipeIDs {
		for _, uid := range userIDs {
			created, err := r.ShareRecipe(ownerID, rid, uid, permission)
			if errors.Is(err, ErrNotFound) {
				res.Skipped++
				continue
			}
			if err != nil {
				return res, err
			}
			applyCount(&res, created)
		}
		for _, fid := range familyIDs {
			created, err := r.ShareRecipeWithFamily(ownerID, rid, fid)
			if errors.Is(err, ErrNotFound) {
				res.Skipped++
				continue
			}
			if err != nil {
				return res, err
			}
			applyCount(&res, created)
		}
	}
	return res, nil
}

// BulkUnshareRecipes revokes userIDs' and familyIDs' access to every recipe in recipeIDs.
// Revocation is idempotent, so a missing grant is simply a no-op (still counted as applied).
func (r *PostgresRepository) BulkUnshareRecipes(ownerID uuid.UUID, recipeIDs, userIDs, familyIDs []uuid.UUID) (BulkShareResult, error) {
	var res BulkShareResult
	for _, rid := range recipeIDs {
		for _, uid := range userIDs {
			if err := r.UnshareRecipe(ownerID, rid, uid); err != nil {
				return res, err
			}
			res.Applied++
		}
		for _, fid := range familyIDs {
			if err := r.UnshareRecipeFromFamily(ownerID, rid, fid); err != nil {
				return res, err
			}
			res.Applied++
		}
	}
	return res, nil
}

// BulkShareCollections is the collections mirror of BulkShareRecipes.
func (r *PostgresRepository) BulkShareCollections(ownerID uuid.UUID, collectionIDs, userIDs, familyIDs []uuid.UUID, permission string) (BulkShareResult, error) {
	var res BulkShareResult
	for _, cid := range collectionIDs {
		for _, uid := range userIDs {
			created, err := r.ShareCollection(ownerID, cid, uid, permission)
			if errors.Is(err, ErrCollectionNotFound) {
				res.Skipped++
				continue
			}
			if err != nil {
				return res, err
			}
			applyCount(&res, created)
		}
		for _, fid := range familyIDs {
			created, err := r.ShareCollectionWithFamily(ownerID, cid, fid)
			if errors.Is(err, ErrCollectionNotFound) {
				res.Skipped++
				continue
			}
			if err != nil {
				return res, err
			}
			applyCount(&res, created)
		}
	}
	return res, nil
}

// BulkUnshareCollections is the collections mirror of BulkUnshareRecipes.
func (r *PostgresRepository) BulkUnshareCollections(ownerID uuid.UUID, collectionIDs, userIDs, familyIDs []uuid.UUID) (BulkShareResult, error) {
	var res BulkShareResult
	for _, cid := range collectionIDs {
		for _, uid := range userIDs {
			if err := r.UnshareCollection(ownerID, cid, uid); err != nil {
				return res, err
			}
			res.Applied++
		}
		for _, fid := range familyIDs {
			if err := r.UnshareCollectionFromFamily(ownerID, cid, fid); err != nil {
				return res, err
			}
			res.Applied++
		}
	}
	return res, nil
}

// applyCount records a share attempt: a freshly created grant counts as applied, an existing
// grant re-written at the same level counts as skipped (nothing changed for the recipient).
func applyCount(res *BulkShareResult, created bool) {
	if created {
		res.Applied++
	} else {
		res.Skipped++
	}
}
