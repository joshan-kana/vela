package config

import "testing"

// Fresh app settings cannot be treated as a substitute for a project's actual schema.
func TestUnconfiguredProjectHasNoFabricatedWorkflowOptions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if values := cfg.GetCustomStates("RANDOM"); len(values) != 0 {
		t.Fatalf("unconfigured project incorrectly gained state values: %v", values)
	}
	if values := cfg.GetCustomPriorities("RANDOM"); len(values) != 0 {
		t.Fatalf("unconfigured project incorrectly gained priorities: %v", values)
	}
	if values := cfg.GetCustomTypes("RANDOM"); len(values) != 0 {
		t.Fatalf("unconfigured project incorrectly gained issue types: %v", values)
	}
	if values := cfg.GetFilteredStates("RANDOM"); len(values) != 0 {
		t.Fatalf("unconfigured project gained filters from another workflow: %v", values)
	}
	if values := cfg.GetFilteredPriorities("RANDOM"); len(values) != 0 {
		t.Fatalf("unconfigured project gained priority filters from another workflow: %v", values)
	}
	if len(cfg.WorkTypes) != 0 {
		t.Fatal("unconfigured server gained invented time-tracking types")
	}
}
