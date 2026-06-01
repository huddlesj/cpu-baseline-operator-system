package cpumodel

import (
	"fmt"
	"sort"
	"strings"
)

const (
	MigrationLabelPrefix = "cpu-model-migration.node.kubevirt.io/"
	ModelLabelPrefix     = "cpu-model.node.kubevirt.io/"
	VendorLabelPrefix    = "cpu-vendor.node.kubevirt.io/"

	StrategyPreferredOrder    = "PreferredOrder"
	StrategyMostCapableCommon = "MostCapableCommon"
	StrategyOldestCommon      = "OldestCommon"
	StrategyManualOnly        = "ManualOnly"
)

type NodeModels struct {
	NodeName string
	Vendor   string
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

func VendorFromLabels(labels map[string]string) string {
	vendors := collectModels(labels, VendorLabelPrefix)
	if len(vendors) == 0 {
		return ""
	}
	sort.Strings(vendors)
	return strings.Join(vendors, ",")
}

func SelectBaseline(nodes []NodeModels, preferred []string, strategy string, rejectMixedVendors bool) (Selection, error) {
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

	selected, warning, err := chooseModel(common, commonModels, preferred, strategy)
	if err != nil {
		return Selection{}, err
	}
	if warning != "" {
		warnings = append(warnings, warning)
	}

	return Selection{
		CommonModels:  commonModels,
		SelectedModel: selected,
		Warnings:      warnings,
	}, nil
}

func NormalizeStrategy(strategy string) string {
	if strategy == "" {
		return StrategyPreferredOrder
	}
	return strategy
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

func chooseModel(common map[string]struct{}, commonModels []string, preferred []string, strategy string) (string, string, error) {
	switch NormalizeStrategy(strategy) {
	case StrategyPreferredOrder:
		selected := choosePreferred(common, preferred)
		if selected != "" {
			return selected, "", nil
		}
		selected = chooseMostCapable(commonModels)
		return selected, "selected most capable common model because preferredModels did not match", nil
	case StrategyMostCapableCommon:
		return chooseMostCapable(commonModels), "", nil
	case StrategyOldestCommon:
		return chooseOldest(commonModels), "", nil
	case StrategyManualOnly:
		selected := choosePreferred(common, preferred)
		if selected == "" {
			return "", "", fmt.Errorf("manual selection requires preferredModels to include a common CPU model")
		}
		return selected, "", nil
	default:
		return "", "", fmt.Errorf("unsupported selectionStrategy %q", strategy)
	}
}

func choosePreferred(common map[string]struct{}, preferred []string) string {
	for _, model := range preferred {
		if _, ok := common[model]; ok {
			return model
		}
	}
	return ""
}

func chooseMostCapable(models []string) string {
	return chooseByCapability(models, true)
}

func chooseOldest(models []string) string {
	return chooseByCapability(models, false)
}

func chooseByCapability(models []string, mostCapable bool) string {
	if len(models) == 0 {
		return ""
	}
	selected := models[0]
	selectedRank := cpuModelRank(selected)
	for _, model := range models[1:] {
		rank := cpuModelRank(model)
		if mostCapable {
			if rank > selectedRank || rank == selectedRank && model > selected {
				selected = model
				selectedRank = rank
			}
			continue
		}
		if rank < selectedRank || rank == selectedRank && model < selected {
			selected = model
			selectedRank = rank
		}
	}
	return selected
}

func cpuModelRank(model string) int {
	ranks := map[string]int{
		"Penryn":                   10,
		"Nehalem":                  20,
		"Nehalem-IBRS":             21,
		"Westmere":                 30,
		"Westmere-IBRS":            31,
		"SandyBridge":              40,
		"SandyBridge-IBRS":         41,
		"IvyBridge":                50,
		"IvyBridge-IBRS":           51,
		"Haswell":                  60,
		"Haswell-IBRS":             61,
		"Haswell-noTSX":            62,
		"Haswell-noTSX-IBRS":       63,
		"Broadwell":                70,
		"Broadwell-IBRS":           71,
		"Broadwell-noTSX":          72,
		"Broadwell-noTSX-IBRS":     73,
		"Skylake-Client":           80,
		"Skylake-Client-IBRS":      81,
		"Skylake-Server":           90,
		"Skylake-Server-IBRS":      91,
		"Cascadelake-Server":       100,
		"Cascadelake-Server-noTSX": 101,
		"Cooperlake":               110,
		"Icelake-Client":           120,
		"Icelake-Server":           130,
		// AMD
		"EPYC":                     200,
		"EPYC-IBPB":                201,
		"EPYC-Rome":                210,
		"EPYC-Rome-v1":             211,
		"EPYC-Milan":               220,
		"EPYC-Milan-v1":            221,
		"EPYC-Genoa":               230,
	}
	if rank, ok := ranks[model]; ok {
		return rank
	}
	return 0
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
