package config_test

import (
	"os"
	"testing"

	"github.com/Luzilla/dnsbl_exporter/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"log/slog"
)

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		file    string
		key     string
		success bool
	}{
		{
			file:    "./../targets.ini",
			key:     "targets",
			success: true,
		},
		{
			file:    "./../rbls.ini",
			key:     "rbl",
			success: true,
		},
		{
			file:    "./does-not-exists.ini",
			key:     "foo",
			success: false,
		},
	}

	for _, tt := range tests {
		tc := tt
		t.Run(tc.file, func(t *testing.T) {
			c := &config.Config{
				Logger: slog.New(slog.NewTextHandler(os.Stderr, nil)),
			}
			_, err := c.LoadFile(tc.file)
			if tc.success {
				assert.NoError(t, err, "tc: "+tc.file)
			} else {
				assert.Error(t, err, "tc: "+tc.file)
			}
		})
	}
}

func TestValidateConfig(t *testing.T) {
	c := &config.Config{
		Logger: slog.New(slog.NewTextHandler(os.Stderr, nil)),
	}

	cfg, err := c.LoadFile("./../targets.ini")
	assert.NoError(t, err)

	// ensure we return an error when the config section does not exist
	err = c.ValidateConfig(cfg, "blah")
	assert.Error(t, err)
}

func TestShippedRblsDoNotContainShutDownHosts(t *testing.T) {
	t.Parallel()

	shutDown := []string{"ix.dnsbl.manitu.net"}

	for _, file := range []string{"./../rbls.ini", "./../rbls-domain.ini"} {
		t.Run(file, func(t *testing.T) {
			c := &config.Config{
				Logger: slog.New(slog.NewTextHandler(os.Stderr, nil)),
			}

			cfg, err := c.LoadFile(file)
			require.NoError(t, err)

			rbls := c.GetRbls(cfg)
			assert.NotEmpty(t, rbls)

			for _, host := range shutDown {
				assert.NotContains(t, rbls, host)
			}
		})
	}
}
