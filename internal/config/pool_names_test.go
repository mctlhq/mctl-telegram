package config

import (
	"slices"
	"testing"
)

func TestLoadPoolNames(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		var c Config
		if err := loadPoolNames(&c); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(c.ManagedPoolNames, defaultManagedPoolNames) || !slices.Equal(c.PAPoolNames, defaultPAPoolNames) {
			t.Fatalf("managed %v pa %v", c.ManagedPoolNames, c.PAPoolNames)
		}
	})
	t.Run("override", func(t *testing.T) {
		t.Setenv("MANAGED_POOL_NAMES", " m1 , m2,")
		var c Config
		if err := loadPoolNames(&c); err != nil || !slices.Equal(c.ManagedPoolNames, []string{"m1", "m2"}) {
			t.Fatalf("names %v err %v", c.ManagedPoolNames, err)
		}
	})
	for name, env := range map[string][2]string{
		"empty":   {"PA_POOL_NAMES", ""},
		"invalid": {"MANAGED_POOL_NAMES", "Bad_Name"},
		"shared":  {"PA_POOL_NAMES", "agent-worker-managed"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(env[0], env[1])
			if err := loadPoolNames(&Config{}); err == nil {
				t.Fatalf("%s=%q: want refusal", env[0], env[1])
			}
		})
	}
}
