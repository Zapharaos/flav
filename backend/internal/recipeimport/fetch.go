// Package recipeimport reads a recipe from a web page, using the schema.org data that recipe sites publish.
package recipeimport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"syscall"
	"time"

	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"go.uber.org/zap"
)

var (
	ErrLinkInvalid = errors.New("import-link-invalid")
	// ErrUnreachable covers the refused addresses too: a distinct error would let a user map the private network.
	ErrUnreachable = errors.New("import-unreachable")
	ErrNoRecipe    = errors.New("import-no-recipe")
)

const maxPageBytes = 5 << 20

// Result is a recipe read from a web page. Nothing is saved: the user reviews it first.
type Result struct {
	Recipe recipes.RecipeInput `json:"recipe"`
	// Cover is the picture of the recipe, empty when there is none or it cannot be used.
	Cover         []byte `json:"cover,omitempty" swaggertype:"string" format:"base64"`
	CoverMimeType string `json:"coverMimeType,omitempty"`
}

// The server fetches addresses chosen by users: these ranges would let them reach the private network.
var (
	blockedV4 = prefixes("0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "224.0.0.0/3")
	publicV6 = netip.MustParsePrefix("2000::/3")
	// Tunnels that carry an IPv4 address, and documentation
	blockedV6 = prefixes("2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")
)

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, p := range list {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	contains := func(p netip.Prefix) bool { return p.Contains(ip) }
	if ip.Is4() {
		return !slices.ContainsFunc(blockedV4, contains)
	}
	return publicV6.Contains(ip) && !slices.ContainsFunc(blockedV6, contains)
}

// refusePrivate runs on the resolved address of each connection, so redirects and DNS tricks are covered.
func refusePrivate(_, address string, _ syscall.RawConn) error {
	addr, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !isPublic(addr.Addr()) {
		return fmt.Errorf("address %s is not public", addr.Addr())
	}
	return nil
}

var client = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		// No Proxy: a proxy would connect in our place, without the check
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, Control: refusePrivate}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
	},
}

// FromURL reads the recipe of a web page and downloads its picture.
func FromURL(ctx context.Context, link string) (Result, error) {
	u, err := parseLink(link)
	if err != nil {
		return Result{}, err
	}

	page, final, err := get(ctx, u.String(), maxPageBytes)
	if err != nil {
		zap.L().Info("Recipe import failed", zap.String("host", u.Hostname()), zap.Error(err))
		return Result{}, ErrUnreachable
	}
	recipe, image, ok := parse(page)
	if !ok {
		return Result{}, ErrNoRecipe
	}
	recipe.SourceLink = u.String()

	res := Result{Recipe: recipe}
	if ref, err := final.Parse(image); err == nil && image != "" {
		// The recipe is still useful without its picture
		cover, _, err := get(ctx, ref.String(), imagesvc.MaxImageBytes())
		mime := http.DetectContentType(cover)
		if err == nil && slices.Contains(imagesvc.AllowedImageMIMEs(), mime) {
			res.Cover, res.CoverMimeType = cover, mime
		}
	}
	return res, nil
}

// Download returns the file at a public web address chosen by a user.
func Download(ctx context.Context, link string, maxBytes int64) ([]byte, error) {
	u, err := parseLink(link)
	if err != nil {
		return nil, err
	}
	data, _, err := get(ctx, u.String(), maxBytes)
	if err != nil {
		zap.L().Info("Download failed", zap.String("host", u.Hostname()), zap.Error(err))
		return nil, ErrUnreachable
	}
	return data, nil
}

func parseLink(link string) (*url.URL, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, ErrLinkInvalid
	}
	u.Fragment = ""
	return u, nil
}

// get returns the content of an address, and that address after the redirects.
func get(ctx context.Context, link string, maxBytes int64) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Flav/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, nil, errors.New("content too large")
	}
	return body, resp.Request.URL, nil
}
