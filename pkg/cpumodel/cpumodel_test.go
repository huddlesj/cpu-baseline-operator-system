package cpumodel

import "testing"

func TestSelectBaselineUsesPreferredCommonModel(t *testing.T) {
	selection, err := SelectBaseline([]NodeModels{
		{NodeName: "node-a", Models: []string{"Haswell-noTSX-IBRS", "Skylake-Client-IBRS"}},
		{NodeName: "node-b", Models: []string{"Haswell-noTSX-IBRS", "IvyBridge", "Skylake-Client-IBRS"}},
	}, []string{"Skylake-Client-IBRS", "Haswell-noTSX-IBRS"}, StrategyPreferredOrder, true)
	if err != nil {
		t.Fatalf("SelectBaseline returned error: %v", err)
	}
	if selection.SelectedModel != "Skylake-Client-IBRS" {
		t.Fatalf("selected model = %q, want Skylake-Client-IBRS", selection.SelectedModel)
	}
}

func TestSelectBaselineRejectsEmptyIntersection(t *testing.T) {
	_, err := SelectBaseline([]NodeModels{
		{NodeName: "node-a", Models: []string{"Skylake-Client-IBRS"}},
		{NodeName: "node-b", Models: []string{"EPYC"}},
	}, nil, StrategyPreferredOrder, true)
	if err == nil {
		t.Fatal("SelectBaseline returned nil error for empty intersection")
	}
}

func TestSelectBaselineMostCapableCommon(t *testing.T) {
	selection, err := SelectBaseline([]NodeModels{
		{NodeName: "node-a", Models: []string{"Penryn", "IvyBridge", "Haswell-noTSX-IBRS"}},
		{NodeName: "node-b", Models: []string{"Penryn", "IvyBridge", "Haswell-noTSX-IBRS"}},
	}, nil, StrategyMostCapableCommon, true)
	if err != nil {
		t.Fatalf("SelectBaseline returned error: %v", err)
	}
	if selection.SelectedModel != "Haswell-noTSX-IBRS" {
		t.Fatalf("selected model = %q, want Haswell-noTSX-IBRS", selection.SelectedModel)
	}
}

func TestSelectBaselineManualOnlyRequiresPreferredCommonModel(t *testing.T) {
	_, err := SelectBaseline([]NodeModels{
		{NodeName: "node-a", Models: []string{"Penryn", "IvyBridge"}},
		{NodeName: "node-b", Models: []string{"Penryn", "IvyBridge"}},
	}, []string{"Skylake-Client-IBRS"}, StrategyManualOnly, true)
	if err == nil {
		t.Fatal("SelectBaseline returned nil error for manual selection without preferred common model")
	}
}

func TestVendorFromLabels(t *testing.T) {
	vendor := VendorFromLabels(map[string]string{
		VendorLabelPrefix + "Intel": "true",
	})
	if vendor != "Intel" {
		t.Fatalf("vendor = %q, want Intel", vendor)
	}
}

func TestModelsFromLabelsPrefersMigrationLabels(t *testing.T) {
	models := ModelsFromLabels(map[string]string{
		MigrationLabelPrefix + "IvyBridge":       "true",
		ModelLabelPrefix + "Skylake-Client-IBRS": "true",
	}, true)
	if len(models) != 1 || models[0] != "IvyBridge" {
		t.Fatalf("models = %#v, want only IvyBridge", models)
	}
}
