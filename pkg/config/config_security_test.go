package config

import (
	"sync"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_RedactedDSN(t *testing.T) {
	cases := []struct {
		name     string
		dsn      string
		contains string
		omits    string
	}{
		{
			name:     "key-value dsn",
			dsn:      "host=localhost user=postgres password=supersecret dbname=wt port=5432 sslmode=disable",
			contains: "password=REDACTED",
			omits:    "supersecret",
		},
		{
			name:     "quoted key-value dsn",
			dsn:      "host=localhost user=postgres password='my secret pass' dbname=wt",
			contains: "password=REDACTED",
			omits:    "my secret pass",
		},
		{
			name:     "postgres url dsn",
			dsn:      "postgres://appuser:" + "topsecret" + "@db.internal:5432/aepyornis?sslmode=require",
			contains: "REDACTED",
			omits:    "topsecret",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Config{Config: model.Config{EnvConfig: model.EnvConfig{DSN: tc.dsn}}}
			redacted := c.RedactedDSN()
			assert.Contains(t, redacted, tc.contains)
			assert.NotContains(t, redacted, tc.omits)
		})
	}
}

func TestConfig_JWTSecretConcurrentAndEntropy(t *testing.T) {
	c := &Config{}
	var wg sync.WaitGroup
	secrets := make([][]byte, 16)
	for i := range secrets {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			secrets[idx] = c.JWTSecret()
		}(i)
	}
	wg.Wait()

	require.GreaterOrEqual(t, len(secrets[0]), 32)
	for i := 1; i < len(secrets); i++ {
		assert.Equal(t, secrets[0], secrets[i])
	}
}
