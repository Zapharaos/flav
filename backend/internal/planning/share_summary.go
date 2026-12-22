package planning

import (
	"github.com/Zapharaos/flav-backend/internal/family"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
)

// shareSummary is implemented by the listing rows that carry the aggregated
// family_shares / shared_with JSON columns, so one decoder serves both entities.
type shareSummary interface {
	rawShareSummary() (familyShares, sharedWith []byte)
	setShareSummary(fams []family.GroupRef, recips []dbutils.ShareRecipient)
}

func (m *MealPlan) rawShareSummary() ([]byte, []byte) { return m.FamilySharesRaw, m.SharedWithRaw }
func (m *MealPlan) setShareSummary(f []family.GroupRef, r []dbutils.ShareRecipient) {
	m.FamilyShares, m.SharedWith = f, r
	m.FamilySharesRaw, m.SharedWithRaw = nil, nil
}

func (s *ShoppingList) rawShareSummary() ([]byte, []byte) { return s.FamilySharesRaw, s.SharedWithRaw }
func (s *ShoppingList) setShareSummary(f []family.GroupRef, r []dbutils.ShareRecipient) {
	s.FamilyShares, s.SharedWith = f, r
	s.FamilySharesRaw, s.SharedWithRaw = nil, nil
}

// decodeShareSummary turns the raw json_agg columns of a listing row into typed slices
// and clears the raw buffers so they never reach the JSON response. Both fields default
// to an empty (non-nil) slice so clients always see `[]`, never `null`.
func decodeShareSummary[T shareSummary](rows []T) error {
	for _, row := range rows {
		rawFams, rawRecips := row.rawShareSummary()
		fams := []family.GroupRef{}
		recips := []dbutils.ShareRecipient{}
		if err := dbutils.DecodeJSONColumn(rawFams, &fams); err != nil {
			return err
		}
		if err := dbutils.DecodeJSONColumn(rawRecips, &recips); err != nil {
			return err
		}
		row.setShareSummary(fams, recips)
	}
	return nil
}
