// Package pagesettings owns the shared page_settings service contract:
// every page registers a page_key, and the key's prefix determines which
// module owns that page's settings.
package pagesettings

import (
	"fmt"
	"strings"

	"hris/internal/platform/dbpolicy"
)

// KeyRule maps a page_key prefix to its owning module.
type KeyRule struct {
	Prefix string
	Owner  dbpolicy.Owner
}

// Registry resolves the owner of a page_key. Matching is per dot-separated
// segment and the longest prefix wins.
type Registry struct {
	rules []KeyRule
}

func NewRegistry() *Registry {
	return &Registry{rules: []KeyRule{}}
}

func (r *Registry) Register(prefix string, owner dbpolicy.Owner) error {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return fmt.Errorf("pagesettings: prefix is required")
	}
	if owner == "" {
		return fmt.Errorf("pagesettings: owner is required for %s", prefix)
	}
	for _, rule := range r.rules {
		if rule.Prefix == prefix {
			return fmt.Errorf("pagesettings: duplicate prefix %s", prefix)
		}
	}
	r.rules = append(r.rules, KeyRule{Prefix: prefix, Owner: owner})
	return nil
}

// OwnerOf returns the owner and true when a rule matches. Unknown page keys
// deliberately return false so callers must register them before writing.
func (r *Registry) OwnerOf(pageKey string) (dbpolicy.Owner, bool) {
	var best KeyRule
	found := false
	for _, rule := range r.rules {
		if !matches(pageKey, rule.Prefix) {
			continue
		}
		if !found || len(rule.Prefix) > len(best.Prefix) {
			best = rule
			found = true
		}
	}
	if !found {
		return "", false
	}
	return best.Owner, true
}

func matches(pageKey, prefix string) bool {
	return pageKey == prefix || strings.HasPrefix(pageKey, prefix+".")
}

// DefaultRegistry is the baseline page_key ownership map.
func DefaultRegistry() *Registry {
	r := NewRegistry()
	mustRegister(r, "admin.employees", dbpolicy.OwnerEmployee)
	mustRegister(r, "admin.attendance", dbpolicy.OwnerAttendance)
	mustRegister(r, "admin.payroll", dbpolicy.OwnerPayroll)
	mustRegister(r, "admin.leave", dbpolicy.OwnerLeave)
	mustRegister(r, "admin.departments", dbpolicy.OwnerOrg)
	mustRegister(r, "admin.organization", dbpolicy.OwnerOrg)
	mustRegister(r, "admin.master", dbpolicy.OwnerMasterData)
	mustRegister(r, "admin.settings", dbpolicy.OwnerMasterData)
	mustRegister(r, "admin.schedule", dbpolicy.OwnerSchedule)
	mustRegister(r, "admin.kasbon", dbpolicy.OwnerKasbon)
	mustRegister(r, "supervisor", dbpolicy.OwnerSupervisor)
	mustRegister(r, "app", dbpolicy.OwnerPlatform)
	return r
}

func mustRegister(r *Registry, prefix string, owner dbpolicy.Owner) {
	if err := r.Register(prefix, owner); err != nil {
		panic(err)
	}
}
