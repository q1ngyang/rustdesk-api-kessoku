package config

import (
	"strings"
	"testing"
)

func TestLegacyOnlineTimeoutConfiguration(t *testing.T) {
	for _, seconds := range []int64{-1, 0, 59, 60, 345, 360, 361} {
		var c Config
		c.Rustdesk.LegacyOnlineTimeoutSeconds = seconds
		err := c.Validate()
		invalid := seconds != 0 && (seconds < 60 || seconds > 360)
		if rejected := err != nil && strings.Contains(err.Error(), "legacy-online-timeout-seconds"); rejected != invalid {
			t.Errorf("seconds=%d, error=%v", seconds, err)
		}
	}
}
