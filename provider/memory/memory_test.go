package memory_test

import (
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

func TestConformance(t *testing.T) {
	providertest.Run(t, func(*testing.T) provider.Provider { return memory.New() })
}
