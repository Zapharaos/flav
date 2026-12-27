package recipeimport

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/recipes"
)

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"93.184.215.14": true, "2606:4700::1111": true,
		"127.0.0.1": false, "10.1.2.3": false, "172.17.0.2": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "224.0.0.1": false, "255.255.255.255": false,
		"::": false, "::1": false, "fd00::1": false, "fe80::1%eth0": false, "ff02::1": false,
		"::ffff:127.0.0.1": false, "64:ff9b::7f00:1": false, "2002:7f00:1::": false,
	} {
		if got := isPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("isPublic(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestFromURLRefusesPrivateAddresses(t *testing.T) {
	reached := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer srv.Close()

	for _, link := range []string{srv.URL, strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)} {
		if _, err := FromURL(t.Context(), link); !errors.Is(err, ErrUnreachable) {
			t.Errorf("FromURL(%s) = %v, want %v", link, err, ErrUnreachable)
		}
	}
	if reached {
		t.Error("the private server was contacted")
	}
	for _, link := range []string{"", "example.com", "file:///etc/passwd", "ftp://example.com", "http://", "https://user:pw@example.com"} {
		if _, err := FromURL(t.Context(), link); !errors.Is(err, ErrLinkInvalid) {
			t.Errorf("FromURL(%q) = %v, want %v", link, err, ErrLinkInvalid)
		}
	}
}

func TestDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("photo")) }))
	defer srv.Close()

	if _, err := Download(t.Context(), srv.URL, 5); !errors.Is(err, ErrUnreachable) {
		t.Errorf("private address: %v, want %v", err, ErrUnreachable)
	}
	if _, err := Download(t.Context(), "file:///etc/passwd", 5); !errors.Is(err, ErrLinkInvalid) {
		t.Errorf("file address: %v, want %v", err, ErrLinkInvalid)
	}

	// The test server is on a private address
	guarded := client
	client = srv.Client()
	defer func() { client = guarded }()
	if data, err := Download(t.Context(), srv.URL, 5); err != nil || string(data) != "photo" {
		t.Errorf("Download = %q, %v", data, err)
	}
	if _, err := Download(t.Context(), srv.URL, 4); !errors.Is(err, ErrUnreachable) {
		t.Errorf("file too large: %v, want %v", err, ErrUnreachable)
	}
}

func TestIngredient(t *testing.T) {
	for in, want := range map[string]string{
		"200 g de farine":                     "200|g|farine|",
		"200g flour":                          "200|g|flour|",
		"3 oeufs":                             "3||oeufs|",
		"sel, poivre":                         "-||sel, poivre|",
		"2 kg d’endives":                      "2|kg|endives|",
		"1,5 l de lait":                       "1.5|l|lait|",
		"0.6666667 l d'eau":                   "0.667|l|eau|",
		"2 cuillères à soupe d'huile d'olive": "2|tbsp|huile d'olive|",
		"1 cuillère à café de sel (ou de miso)": "1|tsp|sel|ou de miso",
		"1/2 càs Miel":            "0.5|tbsp|Miel|",
		"1 c. à c. de cumin":      "1|tsp|cumin|",
		"1/2 gou. Ail":            "0.5|clove|Ail|",
		"1   Fromage (boule)":     "1||Fromage|boule",
		"1 ½ cups sugar, sifted":  "1.5|cup|sugar|sifted",
		"1 1/2 cups of milk":      "1.5|cup|milk|",
		"2-3 tomatoes":            "2||tomatoes|2-3",
		"2 à 3 gousses d'ail":     "2|clove|ail|2 à 3",
		"1 (400 g) can beans":     "1|can|beans|400 g",
		"4 cubes":                 "4||cubes|",
		"1 cm Gingembre (frais)":  "1|cm|Gingembre|frais",
		"1.5 Tran. Saumon (fumé)": "1.5|slice|Saumon|fumé",
		"2 Noisette Beurre":       "2|knob|Beurre|",
		"1 noix de beurre":        "1|knob|beurre|",
		"10 noisettes concassées": "10||noisettes concassées|",
		"2 noix de coco":          "2||noix de coco|",
		"5 citrons":               "5||citrons|",
		"1 grosse carotte":        "1||grosse carotte|",
		"1/0 g de rien":           "-||g de rien|",
	} {
		got := ingredient(in)
		q := "-"
		if got.Quantity != nil {
			q = fmt.Sprint(*got.Quantity)
		}
		if s := strings.Join([]string{q, got.Unit, got.Name, got.Note}, "|"); s != want {
			t.Errorf("ingredient(%q) = %s, want %s", in, s, want)
		}
	}
}

func TestParse(t *testing.T) {
	page := `<html><script type="application/ld+json">{broken</script>
<script data-x type="application/ld+json">{"@context":"https://schema.org","@graph":[
 {"@type":"ItemList","itemListElement":[{"@type":"Recipe","name":"Another one"}]},
 {"@type":["Recipe","Thing"],"name":"Soupe &amp; pain","description":"Une <b>bonne</b>
 soupe","recipeYield":["4","4 personnes"],"prepTime":"PT10M","cookTime":"PT1H","totalTime":"PT1H40M",
 "recipeCategory":"Plat principal","image":[{"@type":"ImageObject","url":"/a.jpg"}],
 "recipeIngredient":["1 oignon","30 cl d'eau"],"suitableForDiet":"https://schema.org/VeganDiet",
 "nutrition":{"calories":"443,3 calories","proteinContent":"7 g","sodiumContent":"400 mg"},
 "recipeInstructions":[{"@type":"HowToSection","name":"Base","itemListElement":[
   {"@type":"HowToStep","name":"Couper.","text":"Couper."},{"@type":"HowToStep","text":"Cuire."}]},"Servir."]}]}</script>`
	r, image, ok := parse([]byte(page))
	if !ok {
		t.Fatal("no recipe found")
	}
	if r.Title != "Soupe & pain" || r.Description != "Une bonne soupe" || r.Servings != 4 || image != "/a.jpg" {
		t.Errorf("wrong identity: %+v, image %q", r, image)
	}
	if r.PrepTimeMinutes != 10 || r.CookTimeMinutes != 60 || r.RestTimeMinutes != 30 {
		t.Errorf("wrong times: %d, %d, %d", r.PrepTimeMinutes, r.CookTimeMinutes, r.RestTimeMinutes)
	}
	if r.Course != recipes.CourseMain || len(r.Diets) != 1 || r.Diets[0] != recipes.DietVegan {
		t.Errorf("wrong course or diets: %q, %v", r.Course, r.Diets)
	}
	if *r.CaloriesKcal != 443.3 || *r.ProteinG != 7 || *r.SaltG != 1 || r.FatG != nil {
		t.Errorf("wrong nutrition: %+v", r.Nutrition)
	}
	if len(r.Ingredients) != 2 || r.Ingredients[1].Name != "eau" {
		t.Errorf("wrong ingredients: %+v", r.Ingredients)
	}
	if fmt.Sprint(r.Steps) != "[{<nil> Base Couper. 0} {<nil>  Cuire. 0} {<nil>  Servir. 0}]" {
		t.Errorf("wrong steps: %v", r.Steps)
	}
	if _, _, ok := parse([]byte(`<script type="application/ld+json">{"@type":"WebPage","name":"x"}</script>`)); ok {
		t.Error("found a recipe in a page without one")
	}
}

func TestUnitsAreKnown(t *testing.T) {
	known := strings.Join(recipes.Units, " ") + " "
	for _, u := range unitWords {
		if !strings.Contains(" "+known, " "+u.unit+" ") {
			t.Errorf("unknown unit %q", u.unit)
		}
	}
}
