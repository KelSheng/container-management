package k8s

import (
	"errors"
	"testing"

	"container-mgmt/internal/domain"
)

func TestSplitRef(t *testing.T) {
	ns, name, err := splitRef("default/my-app-abcd1234")
	if err != nil {
		t.Fatalf("splitRef: %v", err)
	}
	if ns != "default" || name != "my-app-abcd1234" {
		t.Errorf("splitRef = (%q, %q), want (default, my-app-abcd1234)", ns, name)
	}
}

func TestSplitRef_Malformed(t *testing.T) {
	_, _, err := splitRef("not-namespaced")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("splitRef(malformed) error = %v, want ErrInvalidInput", err)
	}
}

func TestSplitRef_ExtraSlashesKeptInName(t *testing.T) {
	// SplitN(..., 2) means only the first "/" is a delimiter; the rest of the
	// string (even if it contains more slashes) is the deployment name.
	ns, name, err := splitRef("ns/name/with/slashes")
	if err != nil {
		t.Fatalf("splitRef: %v", err)
	}
	if ns != "ns" || name != "name/with/slashes" {
		t.Errorf("splitRef = (%q, %q), want (ns, name/with/slashes)", ns, name)
	}
}

func TestK8sMemoryQuantity(t *testing.T) {
	cases := map[string]string{
		"512m": "512Mi",
		"512M": "512Mi",
		"1g":   "1Gi",
		"1G":   "1Gi",
		"128k": "128Ki",
		"128K": "128Ki",
		"":     "",
		"2Gi":  "2Gi", // already in k8s form; last char doesn't match k/m/g so passthrough
	}
	for in, want := range cases {
		if got := k8sMemoryQuantity(in); got != want {
			t.Errorf("k8sMemoryQuantity(%q) = %q, want %q", in, got, want)
		}
	}
}
