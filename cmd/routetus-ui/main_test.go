package main

import (
	"context"
	"strings"
	"testing"
)

func TestListeningOutsideLoopbackNeedsProtection(t *testing.T) {
	t.Setenv("ROUTETUS_MANAGEMENT_TOKEN", strings.Repeat("t", 32))
	stopped, stop := context.WithCancel(context.Background())
	stop()
	for _, tc := range []struct {
		name, password string
		args           []string
		starts         bool
	}{
		{"loopback", "", []string{"--listen", "127.0.0.1:0"}, true},
		{"every interface", "", []string{"--listen", "0.0.0.0:0"}, false},
		{"every interface, published on loopback", "", []string{"--listen", "0.0.0.0:0", "--origin", "http://127.0.0.1:9180"}, true},
		{"every interface with a password", strings.Repeat("p", 16), []string{"--listen", "0.0.0.0:0"}, true},
		{"every interface with a short password", "short", []string{"--listen", "0.0.0.0:0"}, false},
		{"public origin", strings.Repeat("p", 16), []string{"--listen", "0.0.0.0:0", "--origin", "https://routetus.example.com"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(passwordEnv, tc.password)
			if err := run(stopped, tc.args); (err == nil) != tc.starts {
				t.Fatalf("starts = %v: %v", tc.starts, err)
			}
		})
	}
}
