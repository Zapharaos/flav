package recipes

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
)

// TestRepoListCollectionsSearch checks the free-text search on the collection listing
// (case-insensitive, over name and description).
func TestRepoListCollectionsSearch(t *testing.T) {
	repo, owner := newTestRepo(t)

	if _, err := repo.CreateCollection(owner, CollectionInput{Name: "Weeknight dinners", Description: "quick"}); err != nil {
		t.Fatalf("create 1: %v", err)
	}
	if _, err := repo.CreateCollection(owner, CollectionInput{Name: "Desserts", Description: "sweet treats"}); err != nil {
		t.Fatalf("create 2: %v", err)
	}

	// Match on name, case-insensitively.
	got, _, err := repo.ListCollections(owner, CollectionListFilter{Search: "weeknight"})
	if err != nil || len(got) != 1 || got[0].Name != "Weeknight dinners" {
		t.Fatalf("search name = %+v (err %v), want just 'Weeknight dinners'", got, err)
	}
	// Match on description.
	got, _, err = repo.ListCollections(owner, CollectionListFilter{Search: "treats"})
	if err != nil || len(got) != 1 || got[0].Name != "Desserts" {
		t.Fatalf("search description = %+v (err %v), want just 'Desserts'", got, err)
	}
	// No match → empty.
	if got, _, err := repo.ListCollections(owner, CollectionListFilter{Search: "zzz-nope"}); err != nil || len(got) != 0 {
		t.Fatalf("search no-match = %+v (err %v), want empty", got, err)
	}
	// Empty search → all (both created here are present).
	if got, _, err := repo.ListCollections(owner, CollectionListFilter{Search: "  "}); err != nil || len(got) < 2 {
		t.Fatalf("blank search = %d (err %v), want all", len(got), err)
	}
}

// TestRepoCollectionCRUD covers create/list/get/update/delete of named collections,
// name-conflict handling and recipe count.
func TestRepoCollectionCRUD(t *testing.T) {
	repo, owner := newTestRepo(t)

	id, err := repo.CreateCollection(owner, CollectionInput{Name: "Desserts", Description: "sweet"})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}

	// Duplicate name (case-insensitive) is rejected.
	if _, err := repo.CreateCollection(owner, CollectionInput{Name: "desserts"}); err != ErrCollectionNameConflict {
		t.Errorf("duplicate name = %v, want ErrCollectionNameConflict", err)
	}

	col, found, err := repo.GetCollection(owner, id)
	if err != nil || !found {
		t.Fatalf("GetCollection: found=%v err=%v", found, err)
	}
	if col.Name != "Desserts" || col.Description != "sweet" || col.RecipeCount != 0 {
		t.Errorf("collection = %+v", col)
	}

	// Rename.
	if err := repo.UpdateCollection(owner, id, CollectionInput{Name: "Puddings"}); err != nil {
		t.Fatalf("UpdateCollection: %v", err)
	}
	if col, _, _ := repo.GetCollection(owner, id); col.Name != "Puddings" {
		t.Errorf("after rename name = %q", col.Name)
	}

	// Add a recipe → count reflects it.
	rid, _ := repo.Create(owner, sampleInput())
	if err := repo.AddRecipeToCollection(owner, id, rid); err != nil {
		t.Fatalf("AddRecipeToCollection: %v", err)
	}
	// Idempotent re-add.
	if err := repo.AddRecipeToCollection(owner, id, rid); err != nil {
		t.Fatalf("AddRecipeToCollection (repeat): %v", err)
	}
	if col, _, _ := repo.GetCollection(owner, id); col.RecipeCount != 1 {
		t.Errorf("recipe count = %d, want 1", col.RecipeCount)
	}
	recs, total, err := repo.ListCollectionRecipes(owner, id, ListFilter{})
	if err != nil || total != 1 || len(recs) != 1 || recs[0].ID != rid {
		t.Fatalf("ListCollectionRecipes: recs=%d total=%d err=%v", len(recs), total, err)
	}

	// Remove → count back to 0.
	if err := repo.RemoveRecipeFromCollection(owner, id, rid); err != nil {
		t.Fatalf("RemoveRecipeFromCollection: %v", err)
	}
	if col, _, _ := repo.GetCollection(owner, id); col.RecipeCount != 0 {
		t.Errorf("recipe count after remove = %d, want 0", col.RecipeCount)
	}

	// Guards: another user's collection / a missing recipe.
	stranger := insertUser(t, repo.conn)
	if err := repo.AddRecipeToCollection(stranger, id, rid); err != ErrCollectionNotFound {
		t.Errorf("cross-user add = %v, want ErrCollectionNotFound", err)
	}
	if err := repo.AddRecipeToCollection(owner, id, uuid.New()); err != ErrNotFound {
		t.Errorf("add missing recipe = %v, want ErrNotFound", err)
	}

	// Delete.
	if err := repo.DeleteCollection(owner, id); err != nil {
		t.Fatalf("DeleteCollection: %v", err)
	}
	if _, found, _ := repo.GetCollection(owner, id); found {
		t.Error("collection still present after delete")
	}
	if err := repo.DeleteCollection(owner, id); err != ErrCollectionNotFound {
		t.Errorf("delete missing = %v, want ErrCollectionNotFound", err)
	}
}

// TestRepoCollectionRecipeFiltering checks that ListCollectionRecipes honours the
// shared recipe filters and pagination (scoped to the collection's members).
func TestRepoCollectionRecipeFiltering(t *testing.T) {
	repo, owner := newTestRepo(t)

	colID, _ := repo.CreateCollection(owner, CollectionInput{Name: "Mixed"})

	// One published + one draft recipe in the collection, plus one recipe left out.
	pubIn := sampleInput() // "Chocolate mousse", published
	pubID, _ := repo.Create(owner, pubIn)
	draftIn := sampleInput()
	draftIn.Title = "Tomato soup"
	draftIn.Status = StatusDraft
	draftID, _ := repo.Create(owner, draftIn)
	outID, _ := repo.Create(owner, sampleInput())

	for _, rid := range []uuid.UUID{pubID, draftID} {
		if err := repo.AddRecipeToCollection(owner, colID, rid); err != nil {
			t.Fatalf("AddRecipeToCollection: %v", err)
		}
	}

	// No filter → both members, not the outsider.
	all, total, err := repo.ListCollectionRecipes(owner, colID, ListFilter{})
	if err != nil || total != 2 || len(all) != 2 {
		t.Fatalf("unfiltered: total=%d n=%d err=%v", total, len(all), err)
	}
	for _, rec := range all {
		if rec.ID == outID {
			t.Error("outsider recipe leaked into collection listing")
		}
	}

	// Status filter → only the published member.
	pub, total, err := repo.ListCollectionRecipes(owner, colID, ListFilter{Statuses: []string{StatusPublished}})
	if err != nil || total != 1 || len(pub) != 1 || pub[0].ID != pubID {
		t.Fatalf("status filter: total=%d n=%d err=%v", total, len(pub), err)
	}

	// Free-text search scoped to the collection.
	soup, total, err := repo.ListCollectionRecipes(owner, colID, ListFilter{Search: "Tomato"})
	if err != nil || total != 1 || len(soup) != 1 || soup[0].ID != draftID {
		t.Fatalf("search filter: total=%d n=%d err=%v", total, len(soup), err)
	}

	// Pagination: limit 1 returns 1 item but the full total.
	page, total, err := repo.ListCollectionRecipes(owner, colID, ListFilter{Limit: 1})
	if err != nil || total != 2 || len(page) != 1 {
		t.Fatalf("pagination: total=%d n=%d err=%v", total, len(page), err)
	}
}

// TestRepoCollectionNoteFollowsAccess pins the rule that replaced the per-grant
// include_note opt-in (dropped 2026-07-10): whoever can read a recipe reads its note.
// A recipient of a collection share sees the notes of the recipes in it; someone with no
// grant reaches nothing at all.
func TestRepoCollectionNoteFollowsAccess(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)
	stranger := insertUser(t, repo.conn)

	colID, _ := repo.CreateCollection(owner, CollectionInput{Name: "Secret " + uuid.NewString()[:8]})
	in := sampleInput()
	in.Note = "add extra butter"
	rid, _ := repo.Create(owner, in)
	if err := repo.AddRecipeToCollection(owner, colID, rid); err != nil {
		t.Fatalf("AddRecipeToCollection: %v", err)
	}

	// A plain read share is enough: no note opt-in exists any more.
	if _, err := repo.ShareCollection(owner, colID, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareCollection: %v", err)
	}
	recs, _, err := repo.ListCollectionRecipes(viewer, colID, ListFilter{})
	if err != nil || len(recs) != 1 {
		t.Fatalf("ListCollectionRecipes: recs=%d err=%v", len(recs), err)
	}
	if recs[0].Note != "add extra butter" {
		t.Errorf("recipient must see the note, got %q", recs[0].Note)
	}

	// The owner still sees it, obviously.
	own, _, err := repo.ListCollectionRecipes(owner, colID, ListFilter{})
	if err != nil || len(own) != 1 || own[0].Note != "add extra butter" {
		t.Errorf("owner note = %q err=%v", own[0].Note, err)
	}

	// Someone with no grant reaches nothing — access is the only gate.
	if _, _, err := repo.ListCollectionRecipes(stranger, colID, ListFilter{}); err != ErrCollectionNotFound {
		t.Errorf("stranger access = %v, want ErrCollectionNotFound", err)
	}
}

// TestRepoCollectionShare covers sharing a named collection: the recipient gains
// access to its recipes (via the shared-recipe resolution and the dedicated
// shared-collection endpoints), edit grants win, and revocation cuts access.
func TestRepoCollectionShare(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)

	colID, err := repo.CreateCollection(owner, CollectionInput{Name: "Weeknight"})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	inID, _ := repo.Create(owner, sampleInput())
	outID, _ := repo.Create(owner, sampleInput())
	if err := repo.AddRecipeToCollection(owner, colID, inID); err != nil {
		t.Fatalf("AddRecipeToCollection: %v", err)
	}

	// Not shared yet → no access to either recipe, no shared collection.
	if _, _, found, _ := repo.GetSharedRecipe(viewer, inID); found {
		t.Fatal("recipe accessible before share")
	}

	// Share the collection read-only (without exposing private notes) → created.
	if created, err := repo.ShareCollection(owner, colID, viewer, SharePermRead); err != nil || !created {
		t.Fatalf("ShareCollection: created=%v err=%v", created, err)
	}

	// The member recipe is now accessible; the non-member one is not.
	if _, perm, found, err := repo.GetSharedRecipe(viewer, inID); err != nil || !found || perm != SharePermRead {
		t.Fatalf("member access: found=%v perm=%q err=%v", found, perm, err)
	}
	if _, _, found, _ := repo.GetSharedRecipe(viewer, outID); found {
		t.Error("non-member recipe should be inaccessible")
	}

	// The unified collection listing shows it with owner + permission + count.
	sharedList, _, err := repo.ListCollections(viewer, CollectionListFilter{Sources: []string{SourceShared}})
	if err != nil || len(sharedList) != 1 {
		t.Fatalf("ListCollections(source=shared): n=%d err=%v", len(sharedList), err)
	}
	if sharedList[0].Permission != SharePermRead || sharedList[0].OwnerEmail == "" || sharedList[0].RecipeCount != 1 {
		t.Errorf("shared collection = %+v", sharedList[0])
	}

	sc, found, err := repo.GetCollection(viewer, colID)
	if err != nil || !found || sc.Permission != SharePermRead {
		t.Fatalf("GetCollection(viewer): found=%v perm=%q err=%v", found, sc.Permission, err)
	}
	recs, total, err := repo.ListCollectionRecipes(viewer, colID, ListFilter{})
	if err != nil || total != 1 || len(recs) != 1 || recs[0].ID != inID {
		t.Fatalf("ListCollectionRecipes(viewer): recs=%d total=%d err=%v", len(recs), total, err)
	}

	// Upgrade to edit → effective permission on the member recipe follows.
	// Re-share (upgrade to edit) updates the existing grant → created == false.
	if created, err := repo.ShareCollection(owner, colID, viewer, SharePermEdit); err != nil || created {
		t.Fatalf("ShareCollection edit (re-share): created=%v err=%v", created, err)
	}
	if _, perm, _, _ := repo.GetSharedRecipe(viewer, inID); perm != SharePermEdit {
		t.Errorf("effective perm after upgrade = %q, want edit", perm)
	}

	// Sharing guards: a non-owner cannot share the collection.
	if _, err := repo.ShareCollection(viewer, colID, owner, SharePermRead); err != ErrCollectionNotFound {
		t.Errorf("non-owner share = %v, want ErrCollectionNotFound", err)
	}

	// Revoke → access gone.
	if err := repo.UnshareCollection(owner, colID, viewer); err != nil {
		t.Fatalf("UnshareCollection: %v", err)
	}
	if _, _, found, _ := repo.GetSharedRecipe(viewer, inID); found {
		t.Error("member recipe accessible after revoke")
	}
	if _, found, _ := repo.GetCollection(viewer, colID); found {
		t.Error("shared collection accessible after revoke")
	}
}

// makeCollectionFamily puts owner and member in a fresh family group and grants the
// collection to it. Returns the group id.
func makeCollectionFamily(t *testing.T, r *PostgresRepository, owner, member, collectionID uuid.UUID) uuid.UUID {
	t.Helper()
	groupID := uuid.New()
	if _, err := r.conn.Exec(`INSERT INTO family_groups (id, name, updated_at, created_at)
	                          VALUES ($1, $2, now(), now())`, groupID, "fam-"+groupID.String()[:8]); err != nil {
		t.Fatalf("insert family group: %v", err)
	}
	for _, u := range []uuid.UUID{owner, member} {
		if _, err := r.conn.Exec(`INSERT INTO family_members (id, family_group_id, user_id, role, joined_at, created_at)
		                          VALUES ($1, $2, $3, 'member', now(), now())`, uuid.New(), groupID, u); err != nil {
			t.Fatalf("insert family member: %v", err)
		}
	}
	if _, err := r.conn.Exec(`INSERT INTO collection_family_shares (id, collection_id, family_group_id, created_at)
	                          VALUES ($1, $2, $3, now())`, uuid.New(), collectionID, groupID); err != nil {
		t.Fatalf("insert collection family share: %v", err)
	}
	return groupID
}

// TestListCollectionsShareSummary pins the two readings of the aggregated share summary
// embedded in the collection listing: the owner sees every family the collection is
// granted to plus a bounded preview of the explicit recipients; a family member sees only
// the group through which they reach it, and never the other recipients. An explicit
// recipient with no family tie sees neither.
func TestListCollectionsShareSummary(t *testing.T) {
	repo, owner := newTestRepo(t)
	member := insertUser(t, repo.conn)
	outsider := insertUser(t, repo.conn)

	// [] keeps the collection out of the owner's other families, so the grant added by
	// makeCollectionFamily below is the only one and the assertions stay deterministic.
	colID, err := repo.CreateCollection(owner, CollectionInput{
		Name:      "Summary collection " + uuid.NewString()[:8],
		FamilyIDs: &[]uuid.UUID{},
	})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	groupID := makeCollectionFamily(t, repo, owner, member, colID)

	// An explicit recipient, unrelated to the family.
	if _, err := repo.ShareCollection(owner, colID, outsider, SharePermRead); err != nil {
		t.Fatalf("ShareCollection: %v", err)
	}

	find := func(viewer uuid.UUID) Collection {
		t.Helper()
		cols, _, err := repo.ListCollections(viewer, CollectionListFilter{})
		if err != nil {
			t.Fatalf("ListCollections: %v", err)
		}
		for _, c := range cols {
			if c.ID == colID {
				return c
			}
		}
		t.Fatalf("collection %s not visible to %s", colID, viewer)
		return Collection{}
	}

	// Owner: names the family, previews the recipient, counts them all.
	got := find(owner)
	if len(got.FamilyShares) != 1 || got.FamilyShares[0].ID != groupID {
		t.Errorf("owner familyShares = %+v, want the one granted group", got.FamilyShares)
	}
	if len(got.FamilyShares) == 1 && got.FamilyShares[0].Name == "" {
		t.Error("owner familyShares carries no group name")
	}
	if len(got.SharedWith) != 1 || got.SharedWith[0].UserID != outsider.String() {
		t.Errorf("owner sharedWith = %+v, want the one explicit recipient", got.SharedWith)
	}
	if len(got.SharedWith) == 1 && got.SharedWith[0].Permission != SharePermRead {
		t.Errorf("owner sharedWith permission = %q, want read", got.SharedWith[0].Permission)
	}
	if got.ShareCount != 1 {
		t.Errorf("owner shareCount = %d, want 1", got.ShareCount)
	}
	if !got.SharedWithFamily {
		t.Error("owner sharedWithFamily = false, want true")
	}
	if got.FamilySharesRaw != nil || got.SharedWithRaw != nil {
		t.Error("raw json columns must be cleared after decoding")
	}

	// Family member: sees the group giving them access, never the other recipients.
	got = find(member)
	if len(got.FamilyShares) != 1 || got.FamilyShares[0].ID != groupID {
		t.Errorf("member familyShares = %+v, want the group they belong to", got.FamilyShares)
	}
	if len(got.SharedWith) != 0 {
		t.Errorf("member must not enumerate other recipients, got %+v", got.SharedWith)
	}
	if got.Source != SourceFamily {
		t.Errorf("member source = %q, want family", got.Source)
	}

	// Explicit recipient with no family tie: no family names, no recipient list.
	got = find(outsider)
	if len(got.FamilyShares) != 0 {
		t.Errorf("outsider must not see family groups they are not in, got %+v", got.FamilyShares)
	}
	if len(got.SharedWith) != 0 {
		t.Errorf("outsider must not enumerate recipients, got %+v", got.SharedWith)
	}
	if got.SharedWithFamily {
		t.Error("outsider sharedWithFamily = true, want false")
	}
	if got.Source != SourceShared {
		t.Errorf("outsider source = %q, want shared (the UI's 'shared' tag)", got.Source)
	}

	// GetCollection must agree with the listing for the owner.
	detail, found, err := repo.GetCollection(owner, colID)
	if err != nil || !found {
		t.Fatalf("GetCollection: found=%v err=%v", found, err)
	}
	if len(detail.FamilyShares) != 1 || len(detail.SharedWith) != 1 {
		t.Errorf("GetCollection summary = fams:%+v recips:%+v, want 1 and 1", detail.FamilyShares, detail.SharedWith)
	}
	if len(detail.FamilyIDs) != 1 || detail.FamilyIDs[0] != groupID {
		t.Errorf("GetCollection familyIds = %+v, want the granted group (parity with the other entities)", detail.FamilyIDs)
	}
}

// TestListCollectionsPagination pins that the Sources filter and the pagination compose
// correctly. They must BOTH be applied in SQL: a LIMIT applied before a Go-side source
// filter would return short pages, and a total computed after it would be wrong.
func TestListCollectionsPagination(t *testing.T) {
	repo, owner := newTestRepo(t)
	other := insertUser(t, repo.conn)

	tag := uuid.NewString()[:8]
	// Three of the viewer's own collections...
	for i := 0; i < 3; i++ {
		if _, err := repo.CreateCollection(owner, CollectionInput{
			Name:      fmt.Sprintf("pg-%s-mine-%d", tag, i),
			FamilyIDs: &[]uuid.UUID{},
		}); err != nil {
			t.Fatalf("CreateCollection mine: %v", err)
		}
	}
	// ...plus two shared with them by a stranger, interleaved by name so a naive
	// "paginate then filter" would drop rows from the mine-only page.
	for i := 0; i < 2; i++ {
		id, err := repo.CreateCollection(other, CollectionInput{
			Name:      fmt.Sprintf("pg-%s-alien-%d", tag, i),
			FamilyIDs: &[]uuid.UUID{},
		})
		if err != nil {
			t.Fatalf("CreateCollection other: %v", err)
		}
		if _, err := repo.ShareCollection(other, id, owner, SharePermRead); err != nil {
			t.Fatalf("ShareCollection: %v", err)
		}
	}

	// No source filter: 5 accessible, total reflects the whole match set.
	all, total, err := repo.ListCollections(owner, CollectionListFilter{Search: "pg-" + tag})
	if err != nil || total != 5 || len(all) != 5 {
		t.Fatalf("unfiltered: total=%d n=%d err=%v, want 5/5", total, len(all), err)
	}

	// source=mine narrows both the page AND the total.
	mine, total, err := repo.ListCollections(owner, CollectionListFilter{
		Search:  "pg-" + tag,
		Sources: []string{SourceMine},
	})
	if err != nil || total != 3 || len(mine) != 3 {
		t.Fatalf("source=mine: total=%d n=%d err=%v, want 3/3", total, len(mine), err)
	}
	for _, c := range mine {
		if c.Source != SourceMine {
			t.Errorf("source=mine returned a %q collection", c.Source)
		}
	}

	// A limit yields a short page but the untruncated total — and the page must be full,
	// which is only true if the source filter ran in SQL before the LIMIT.
	page, total, err := repo.ListCollections(owner, CollectionListFilter{
		Search:  "pg-" + tag,
		Sources: []string{SourceMine},
		Limit:   2,
	})
	if err != nil || total != 3 || len(page) != 2 {
		t.Fatalf("limit=2: total=%d n=%d err=%v, want total 3 and a full page of 2", total, len(page), err)
	}

	// The offset walks the same ordering (lower(name)) without overlap.
	next, _, err := repo.ListCollections(owner, CollectionListFilter{
		Search:  "pg-" + tag,
		Sources: []string{SourceMine},
		Limit:   2,
		Offset:  2,
	})
	if err != nil || len(next) != 1 {
		t.Fatalf("offset=2: n=%d err=%v, want the last 1", len(next), err)
	}
	if next[0].ID == page[0].ID || next[0].ID == page[1].ID {
		t.Error("offset page overlaps the first page")
	}

	// source=shared sees only the stranger's two.
	shared, total, err := repo.ListCollections(owner, CollectionListFilter{
		Search:  "pg-" + tag,
		Sources: []string{SourceShared},
	})
	if err != nil || total != 2 || len(shared) != 2 {
		t.Fatalf("source=shared: total=%d n=%d err=%v, want 2/2", total, len(shared), err)
	}

	// Limit is clamped, not honoured blindly.
	f := CollectionListFilter{Limit: MaxLimit + 100}
	f.Normalize()
	if f.Limit != MaxLimit {
		t.Errorf("Normalize did not clamp limit: %d", f.Limit)
	}
}

// TestRepoCollectionCovers checks which images illustrate a listed collection: the cover
// first, never a video, and not the drafts of someone else.
func TestRepoCollectionCovers(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)
	colID, err := repo.CreateCollection(owner, CollectionInput{Name: "Covers", FamilyIDs: &[]uuid.UUID{}})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	if _, err := repo.ShareCollection(owner, colID, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareCollection: %v", err)
	}
	add := func(status string, roles ...string) map[string]uuid.UUID {
		in := sampleInput()
		in.Status = status
		rid, err := repo.Create(owner, in)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if err := repo.AddRecipeToCollection(owner, colID, rid); err != nil {
			t.Fatalf("AddRecipeToCollection: %v", err)
		}
		ids := map[string]uuid.UUID{}
		for _, role := range roles {
			img := RecipeImage{ID: uuid.New(), RecipeID: rid, UserID: owner, Role: role, FileName: "x", StorageKey: uuid.NewString()}
			if err := repo.CreateRecipeImage(img); err != nil {
				t.Fatalf("CreateRecipeImage: %v", err)
			}
			ids[role] = img.ID
		}
		return ids
	}
	published := add(StatusPublished, ImageGallery, ImageCover)
	draft := add(StatusDraft, ImageCover)
	add(StatusPublished, ImageVideo)

	covers := func(user uuid.UUID) map[uuid.UUID]bool {
		cols, _, err := repo.ListCollections(user, CollectionListFilter{Search: "Covers"})
		if err != nil || len(cols) != 1 {
			t.Fatalf("ListCollections = %d collections (err %v), want 1", len(cols), err)
		}
		got := map[uuid.UUID]bool{}
		for _, c := range cols[0].Covers {
			got[c.ImageID] = true
		}
		return got
	}
	if got := covers(owner); len(got) != 2 || !got[published[ImageCover]] || !got[draft[ImageCover]] {
		t.Errorf("owner covers = %v, want the published and the draft covers", got)
	}
	if got := covers(viewer); len(got) != 1 || !got[published[ImageCover]] {
		t.Errorf("viewer covers = %v, want only the published cover", got)
	}
}

// TestRepoThumbs covers the pictures of the dashboard: the order asked, the cover before the
// other images, never a video, and only up to the limit.
func TestRepoThumbs(t *testing.T) {
	repo, owner := newTestRepo(t)
	recipe := func(roles ...string) (uuid.UUID, map[string]uuid.UUID) {
		rid, err := repo.Create(owner, sampleInput())
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		ids := map[string]uuid.UUID{}
		for _, role := range roles {
			img := RecipeImage{ID: uuid.New(), RecipeID: rid, UserID: owner, Role: role, FileName: "x", StorageKey: uuid.NewString()}
			if err := repo.CreateRecipeImage(img); err != nil {
				t.Fatalf("CreateRecipeImage: %v", err)
			}
			ids[role] = img.ID
		}
		return rid, ids
	}
	a, aImgs := recipe(ImageGallery, ImageCover)
	b, _ := recipe(ImageVideo)
	c, cImgs := recipe(ImageGallery)

	covers, err := repo.RecipeCovers([]uuid.UUID{c, b, a}, 5)
	if err != nil || len(covers) != 2 || covers[0].ImageID != cImgs[ImageGallery] || covers[1].ImageID != aImgs[ImageCover] {
		t.Fatalf("RecipeCovers = %v (err %v), want c then the cover of a", covers, err)
	}
	if covers, err = repo.RecipeCovers([]uuid.UUID{a, c}, 1); err != nil || len(covers) != 1 || covers[0].RecipeID != a {
		t.Fatalf("RecipeCovers(limit 1) = %v (err %v), want a only", covers, err)
	}

	var ingredients []uuid.UUID
	for range 2 {
		id, err := repo.CreateIngredient(owner, "Thumb "+uuid.NewString())
		if err != nil {
			t.Fatalf("CreateIngredient: %v", err)
		}
		ingredients = append(ingredients, id)
	}
	img := IngredientImage{ID: uuid.New(), IngredientID: ingredients[1], FileName: "x", StorageKey: uuid.NewString()}
	if err := repo.CreateIngredientImage(img); err != nil {
		t.Fatalf("CreateIngredientImage: %v", err)
	}
	thumbs, err := repo.IngredientThumbs(ingredients, 5)
	if err != nil || len(thumbs) != 1 || thumbs[0].ImageID != img.ID {
		t.Fatalf("IngredientThumbs = %v (err %v), want the second ingredient only", thumbs, err)
	}
}
