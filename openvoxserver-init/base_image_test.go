package openvoxserverinit

import (
	"os"
	"regexp"
	"testing"
)

// The released image is built on a pinned openvoxserver, and development
// runs that same one: a difference between them is how the console lost
// its access to the environment cache in production only.
func TestBaseImageIsPinnedAndDevelopmentRunsTheSameOne(t *testing.T) {
	find := func(file, pattern string) string {
		t.Helper()
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(pattern).FindSubmatch(b)
		if m == nil {
			t.Fatalf("%s: nothing matches %s", file, pattern)
		}
		return string(m[1])
	}
	const pinned = `(\d+\.\d+\.\d+-\d+@sha256:[0-9a-f]{64})`
	image := find("../Dockerfile.openvoxserver", `(?m)^FROM ghcr\.io/openvoxproject/openvoxserver:`+pinned+`$`)
	development := find("../docker-compose.override.yml", `openvoxserver:\$\{OPENVOX_VERSION:-`+pinned+`\}`)
	if image != development {
		t.Errorf("Dockerfile.openvoxserver is built on %s but docker-compose.override.yml defaults to %s", image, development)
	}
}
