package agentdist

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"strings"
	"testing"
)

func fakeDeb(t *testing.T, control string) []byte {
	t.Helper()
	var tarball bytes.Buffer
	gz := gzip.NewWriter(&tarball)
	tw := tar.NewWriter(gz)
	for _, f := range [][2]string{{"./postinst", "#!/bin/sh\n"}, {"./control", control}} {
		if err := tw.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1]))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	var deb bytes.Buffer
	deb.WriteString("!<arch>\n")
	member := func(name string, data []byte) {
		fmt.Fprintf(&deb, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", name, 0, 0, 0, "100644", len(data))
		deb.Write(data)
		if len(data)%2 == 1 {
			deb.WriteByte('\n')
		}
	}
	member("debian-binary", []byte("2.0\n"))
	member("odd", []byte("abc")) // members are padded to an even length
	member("control.tar.gz", tarball.Bytes())
	member("data.tar.gz", nil)
	return deb.Bytes()
}

// apt offers a package again and again when the index describes it
// differently from the package a node installed.
func TestAptPackages_DescribeThePackageAsItDescribesItself(t *testing.T) {
	const control = "Package: node-agent-client\nVersion: 1.0\nSection: \nArchitecture: amd64\nInstalled-Size: 13482\nDepends: libc6\nDescription: short\n longer\n .\n more\n"
	e := manifestEntry{Format: "deb", Arch: "amd64", Version: "1.0", Filename: "x.deb", SHA256: "abc", Size: 7}
	r := &packageRepo{debFiles: map[string][]byte{"x.deb": fakeDeb(t, control)}, aptPackages: map[string][]byte{}, aptPackagesGz: map[string][]byte{}}
	if err := r.buildAptMetadata([]manifestEntry{e}); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(control, "Section: \n", "", 1) +
		"Filename: pool/main/n/node-agent-client/x.deb\nSize: 7\nSHA256: abc\n\n"
	if got := string(r.aptPackages["amd64"]); got != want {
		t.Errorf("index:\n%s\nwant:\n%s", got, want)
	}
}

func TestDebControl_Malformed(t *testing.T) {
	good := fakeDeb(t, "Package: x\n")
	for name, deb := range map[string][]byte{
		"empty": nil, "not a deb": []byte("hello"), "magic only": []byte("!<arch>\n"), "cut short": good[:200],
	} {
		if _, err := debControl(deb); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The packages this build really embeds.
func TestAptPackages_EmbeddedPackagesHaveInstalledSize(t *testing.T) {
	h := NewHandlers(Config{})
	requireRepo(t, h)
	for arch, data := range h.repo.aptPackages {
		if !strings.Contains(string(data), "\nInstalled-Size: ") {
			t.Errorf("%s: no Installed-Size in\n%s", arch, data)
		}
	}
}
