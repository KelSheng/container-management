package docker

import (
	"testing"

	dockercontainer "github.com/moby/moby/api/types/container"

	"container-mgmt/internal/domain"
)

func TestMapStatus(t *testing.T) {
	cases := []struct {
		in   dockercontainer.ContainerState
		want domain.ContainerStatus
	}{
		{dockercontainer.StateRunning, domain.ContainerStatusRunning},
		{dockercontainer.StateCreated, domain.ContainerStatusStopped},
		{dockercontainer.StateExited, domain.ContainerStatusStopped},
		{dockercontainer.StatePaused, domain.ContainerStatusStopped},
		{dockercontainer.StateDead, domain.ContainerStatusStopped},
		{dockercontainer.ContainerState("restarting"), domain.ContainerStatusError},
	}
	for _, tc := range cases {
		if got := mapStatus(tc.in); got != tc.want {
			t.Errorf("mapStatus(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseCPULimit(t *testing.T) {
	cases := []struct {
		in      string
		want    float64
		wantErr bool
	}{
		{"1", 1, false},
		{"0.5", 0.5, false},
		{"2.25", 2.25, false},
		{"not-a-number", 0, true},
		{"", 0, true},
	}
	for _, tc := range cases {
		got, err := parseCPULimit(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseCPULimit(%q) error = nil, want error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseCPULimit(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("parseCPULimit(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
