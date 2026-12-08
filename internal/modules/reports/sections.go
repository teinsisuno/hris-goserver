package reports

import (
	"fmt"
	"sort"
	"strings"
)

const (
	unplacedSectionKey   = "__unplaced"
	unplacedSectionLabel = "BELUM DITEMPATKAN"
)

// ReportSection is one named block of the report table. Groups are employee
// group codes (the payroll group label). A group may live in only one section.
type ReportSection struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Groups []string `json:"groups"`
}

type sectionPlan struct {
	Key     string
	Label   string
	Buckets []groupBucket
}

// normalizeReportSections accepts the current array form and the legacy map
// form ({A:[codes]}) so old payroll/report configs keep working.
func normalizeReportSections(raw any, labels map[string]string) []ReportSection {
	out := make([]ReportSection, 0)
	switch value := raw.(type) {
	case []ReportSection:
		for _, section := range value {
			out = append(out, ReportSection{
				Key:    strings.TrimSpace(section.Key),
				Label:  strings.TrimSpace(section.Label),
				Groups: uniqueStrings(section.Groups),
			})
		}
	case []any:
		for i, item := range value {
			row, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key := strings.TrimSpace(stringValue(row["key"]))
			if key == "" {
				key = sectionLetter(i)
			}
			label := strings.TrimSpace(stringValue(row["label"]))
			if label == "" && labels != nil {
				label = strings.TrimSpace(labels[key])
			}
			if label == "" {
				label = key
			}
			out = append(out, ReportSection{
				Key:    key,
				Label:  label,
				Groups: uniqueStrings(stringSliceValue(row["groups"])),
			})
		}
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			label := ""
			if labels != nil {
				label = strings.TrimSpace(labels[key])
			}
			if label == "" {
				label = key
			}
			out = append(out, ReportSection{
				Key:    key,
				Label:  label,
				Groups: uniqueStrings(stringSliceValue(value[key])),
			})
		}
	}
	return out
}

func validateReportSections(sections []ReportSection) error {
	if len(sections) == 0 {
		return fmt.Errorf("minimal satu section harus ada")
	}
	seenKey := map[string]bool{}
	seenGroup := map[string]string{}
	for _, section := range sections {
		key := strings.TrimSpace(section.Key)
		if key == "" {
			return fmt.Errorf("kode section wajib diisi")
		}
		if seenKey[key] {
			return fmt.Errorf("kode section %s duplikat", key)
		}
		seenKey[key] = true
		if len([]rune(strings.TrimSpace(section.Label))) > 60 {
			return fmt.Errorf("nama section %s maksimal 60 karakter", key)
		}
		for _, group := range section.Groups {
			group = strings.TrimSpace(group)
			if group == "" {
				continue
			}
			if previous, ok := seenGroup[group]; ok {
				return fmt.Errorf("grup %s sudah ditempatkan di section %s", group, previous)
			}
			seenGroup[group] = key
		}
	}
	return nil
}

// buildSectionPlans maps group buckets to the configured sections. Groups that
// are not placed in any section are returned last under BELUM DITEMPATKAN so
// no employee disappears from the report. With no config it falls back to one
// section per group, preserving the old report layout.
func buildSectionPlans(sections []ReportSection, buckets []groupBucket) []sectionPlan {
	byCode := make(map[string]groupBucket, len(buckets))
	for _, bucket := range buckets {
		byCode[bucket.Code] = bucket
	}

	if len(sections) == 0 {
		plans := make([]sectionPlan, 0, len(buckets))
		for i, bucket := range buckets {
			plans = append(plans, sectionPlan{
				Key:     bucket.Code,
				Label:   sectionLetter(i) + ". " + strings.ToUpper(bucket.Label),
				Buckets: []groupBucket{bucket},
			})
		}
		return plans
	}

	used := map[string]bool{}
	plans := make([]sectionPlan, 0, len(sections)+1)
	for _, section := range sections {
		plan := sectionPlan{Key: section.Key, Label: section.Label}
		if plan.Label == "" {
			plan.Label = section.Key
		}
		for _, code := range section.Groups {
			bucket, ok := byCode[code]
			if !ok || used[code] {
				continue
			}
			plan.Buckets = append(plan.Buckets, bucket)
			used[code] = true
		}
		if len(plan.Buckets) > 0 {
			plans = append(plans, plan)
		}
	}

	unplaced := make([]groupBucket, 0)
	for _, bucket := range buckets {
		if !used[bucket.Code] {
			unplaced = append(unplaced, bucket)
		}
	}
	if len(unplaced) > 0 {
		plans = append(plans, sectionPlan{
			Key:     unplacedSectionKey,
			Label:   unplacedSectionLabel,
			Buckets: unplaced,
		})
	}
	return plans
}

func stringValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	default:
		return ""
	}
}

func stringSliceValue(v any) []string {
	switch value := v.(type) {
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			if text, ok := item.(string); ok {
				out = append(out, strings.TrimSpace(text))
			}
		}
		return out
	case []string:
		return value
	default:
		return nil
	}
}

func uniqueStrings(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
