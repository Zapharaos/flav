package recipes

import (
	"sync"

	"github.com/google/uuid"
)

// Library kinds identify which shared library an entry belongs to. Used by the
// creation hook (and the image-autofetch machinery downstream).
const (
	LibraryIngredient = "ingredient"
	LibraryUtensil    = "utensil"
)

var (
	_hookMu               sync.RWMutex
	libraryEntryCreatedFn func(kind string, id uuid.UUID, name string)
)

// SetLibraryEntryCreatedHook registers a callback fired whenever a NEW shared
// library entry (ingredient or utensil) is created — whether explicitly or
// implicitly while resolving a recipe's by-name references. The callback must be
// non-blocking (e.g. enqueue work); it runs on the creating goroutine. Passing nil
// clears it. This keeps the persistence layer decoupled from image fetching (which
// lives in imagesvc): the app wires the two together at startup.
func SetLibraryEntryCreatedHook(fn func(kind string, id uuid.UUID, name string)) {
	_hookMu.Lock()
	defer _hookMu.Unlock()
	libraryEntryCreatedFn = fn
}

// fireLibraryEntryCreated invokes the registered hook, if any.
func fireLibraryEntryCreated(kind string, id uuid.UUID, name string) {
	_hookMu.RLock()
	fn := libraryEntryCreatedFn
	_hookMu.RUnlock()
	if fn != nil {
		fn(kind, id, name)
	}
}
