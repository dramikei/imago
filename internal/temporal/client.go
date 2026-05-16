package temporal

import (
	"fmt"

	"github.com/dramikei/imago/internal/config"
	"go.temporal.io/sdk/client"
)

func NewClient(cfg *config.TemporalConfig) (client.Client, error) {
	c, err := client.Dial(client.Options{
		HostPort:  cfg.HostPort,
		Namespace: cfg.Namespace,
	})
	if err != nil {
		return nil, fmt.Errorf("temporal dial: %w", err)
	}
	return c, nil
}
