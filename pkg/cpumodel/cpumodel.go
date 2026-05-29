package cpumodel

import (
	"fmt"
	"sort"
	"strings"
)

const (
	MigrationLabelPrefix = "cpu-model-migration.node.kubevirt.io/"
	ModelLabelPrefix     = "cpu-model.node.kubevirt.io/"
)

type NodeModels struct {
	NodeName string
	Models   []string
}

type Selection struct {
	CommonModels  []string
	SelectedModel string
	Warnings      []string
}

func ModelsFromLabels(labels map[string]string, allowNonMigrationLabels bool) []string {
	models := collectModels(labels, MigrationLabelPrefix)
	if len(models) == 0 && allowNonMigrationLabels {
		models = collectModels(labels, ModelLabelPrefix)
	}
	sort.Strings(models)
	return models
}

func SelectBaseline(nodes []NodeModels, preferred []string, rejectMixedVendors bool) (Selection, error) {
	if len(nodes) == 0 {
		return Selection{}, fmt.Errorf("no eligible nodes found")
	}

	common := map[string]struct{}{}
	for i, node := range nodes {
		nodeSet := sliceSet(node.Models)
		if len(nodeSet) == 0 {
			return Selection{}, fmt.Errorf("node %q has no CPU model labels", node.NodeName)
		}
		if i == 0 {
			common = nodeSet
			continue
		}
		for model := range common {
			if _, ok := nodeSet[model]; !ok {
				delete(common, model)
			}
		}
	}

	commonModels := setSlice(common)
	if len(commonModels) == 0 {
		return Selection{}, fmt.Errorf("no common CPU model found across eligible nodes")
	}

	warnings := []string{}
	if rejectMixedVendors && hasMixedVendorHints(commonModels) {
		return Selection{}, fmt.Errorf("common CPU models include mixed vendor hints")
	}

	selected := choosePreferred(common, preferred)
	if selected == "" {
		selected = commonModels[0]
		warnings = append(warnings, "selected lexicographically first common model because preferredModels did not match")
	}

	return Selection{
		CommonModels:  commonModels,
		SelectedModel: selected,
		Warnings:      warnings,
	}, nil
}

func collectModels(labels map[string]string, prefix string) []string {
	models := make([]string, 0)
	for key := range labels {
		if strings.HasPrefix(key, prefix) {
			model := strings.TrimPrefix(key, prefix)
			if model != "" {
				models = append(models, model)
			}
		}
	}
	return models
}

func choosePreferred(common map[string]struct{}, preferred []string) string {
	for _, model := range preferred {
		if _, ok := common[model]; ok {
			return model
		}
	}
	return ""
}

func sliceSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, item := range items {
		if item != "" {
			out[item] = struct{}{}
		}
	}
	return out
}

func setSlice(items map[string]struct{}) []string {
	out := make([]string, 0, len(items))
	for item := range items {
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func hasMixedVendorHints(models []string) bool {
	hasAMD := false
	hasIntel := false
	for _, model := range models {
		lower := strings.ToLower(model)
		if strings.Contains(lower, "epyc") || strings.Contains(lower, "opteron") {
			hasAMD = true
		}
		if strings.Contains(lower, "intel") || strings.Contains(lower, "westmere") || strings.Contains(lower, "sandybridge") ||
			strings.Contains(lower, "ivybridge") || strings.Contains(lower, "haswell") || strings.Contains(lower, "broadwell") ||
			strings.Contains(lower, "skylake") || strings.Contains(lower, "cascadelake") ||
			strings.Contains(lower, "cooperlake") || strings.Contains(lower, "icelake") {
			hasIntel = true
		}
	}
	return hasAMD && hasIntel
}
