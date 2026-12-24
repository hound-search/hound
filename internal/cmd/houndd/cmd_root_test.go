package houndd

import (
	"testing"

	"github.com/spf13/pflag"
)

func TestRootFlagsDevMode(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantErr     bool
		wantEnabled bool
		wantRoot    string
		wantPort    int
		wantString  string
	}{
		{
			name:        "disabled by default",
			args:        nil,
			wantEnabled: false,
			wantString:  "disabled",
		},
		{
			name:        "v1 default",
			args:        []string{"--dev"},
			wantEnabled: true,
			wantRoot:    ".",
			wantPort:    6081,
			wantString:  devModeDefault,
		},
		{
			name:        "v2 default",
			args:        []string{"--v2-ui", "--dev"},
			wantEnabled: true,
			wantRoot:    "./ui",
			wantPort:    6081,
			wantString:  devModeDefault,
		},
		{
			name:        "v2 default reversed flag order",
			args:        []string{"--dev", "--v2-ui"},
			wantEnabled: true,
			wantRoot:    "./ui",
			wantPort:    6081,
			wantString:  devModeDefault,
		},
		{
			name:        "explicit port",
			args:        []string{"--dev=5173"},
			wantEnabled: true,
			wantRoot:    ".",
			wantPort:    5173,
			wantString:  ".:5173",
		},
		{
			name:        "explicit root and port overrides v2 default",
			args:        []string{"--v2-ui", "--dev=./custom:5173"},
			wantEnabled: true,
			wantRoot:    "./custom",
			wantPort:    5173,
			wantString:  "./custom:5173",
		},
		{
			name:    "invalid port",
			args:    []string{"--dev=notaport"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var flags rootFlags
			fs := pflag.NewFlagSet("houndd", pflag.ContinueOnError)
			flags.Register(fs)

			err := fs.Parse(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected parse error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected parse error: %v", err)
			}

			got := flags.devMode()
			if got.IsEnabled() != tt.wantEnabled {
				t.Fatalf("IsEnabled() = %v, want %v", got.IsEnabled(), tt.wantEnabled)
			}
			if got.Root != tt.wantRoot || got.Port != tt.wantPort {
				t.Errorf("devMode() = {%q, %d}, want {%q, %d}", got.Root, got.Port, tt.wantRoot, tt.wantPort)
			}
			if gotStr := flags.Dev.String(); gotStr != tt.wantString {
				t.Errorf("Dev.String() = %q, want %q", gotStr, tt.wantString)
			}
		})
	}
}
