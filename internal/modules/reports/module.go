package reports

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/core"
)

// Mount registers the reports module routes. Handlers live in this package.
func Mount(r chi.Router, d *core.Deps) {
	_ = r
	_ = d
}
