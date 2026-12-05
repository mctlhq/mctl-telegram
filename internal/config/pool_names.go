package config

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
)

// Default pool names, matching the deployments the runbook mints tokens for.
var (
	defaultManagedPoolNames = []string{"agent-worker-managed", "agent-worker-managed-preview"}
	defaultPAPoolNames      = []string{"agent-worker-pa", "agent-worker-pa-preview"}
)

// loadPoolNames reads which pool token names each claim route accepts. A
// name on both lists is refused: it is the cross-claim the lists exist to
// prevent. Pool names are identifiers, not secrets.
func loadPoolNames(c *Config) error {
	var err error
	if c.ManagedPoolNames, err = poolNameList("MANAGED_POOL_NAMES", defaultManagedPoolNames); err != nil {
		return err
	}
	if c.PAPoolNames, err = poolNameList("PA_POOL_NAMES", defaultPAPoolNames); err != nil {
		return err
	}
	for _, name := range c.ManagedPoolNames {
		if slices.Contains(c.PAPoolNames, name) {
			return fmt.Errorf("pool name %q is in both MANAGED_POOL_NAMES and PA_POOL_NAMES", name)
		}
	}
	return nil
}

func poolNameList(env string, def []string) ([]string, error) {
	raw, set := os.LookupEnv(env)
	if !set {
		return slices.Clone(def), nil
	}
	var names []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if !localjwt.ValidPoolName(name) {
			return nil, fmt.Errorf("%s: invalid pool name %q", env, name)
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, errors.New(env + " is set but names no pool")
	}
	return names, nil
}
