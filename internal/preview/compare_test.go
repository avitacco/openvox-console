package preview

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/taskcatalog"
)

func recorded(t *testing.T, name string) *taskcatalog.Catalog {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Catalog *taskcatalog.Catalog `json:"catalog"`
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out.Catalog
}

type params = map[string]any

func res(typ, title string, p params, sensitive ...string) taskcatalog.Resource {
	return taskcatalog.Resource{Type: typ, Title: title, Parameters: p, Sensitive: sensitive}
}

func cat(env string, resources ...taskcatalog.Resource) *taskcatalog.Catalog {
	return &taskcatalog.Catalog{Environment: env, Resources: resources}
}

func diffOf(t *testing.T, a, b *taskcatalog.Catalog) (Diff, string) {
	t.Helper()
	d := Compare(a, b, nil).Diff()
	raw, _, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return d, string(raw)
}

// Two catalogs recorded from a real openvoxserver (evidence 1.1): the
// branch stops a service, changes a file's text and a password. The
// notify "random" differs on every compile and "trusted" prints the
// environment's name.
func TestCompare_Recorded(t *testing.T) {
	base, candidate := recorded(t, "cat-production.json"), recorded(t, "cat-feature_x.json")
	unstable := map[Unstable]bool{{Type: "Notify", Title: "random", Param: "message"}: true}
	c := Compare(base, candidate, unstable)
	d := c.Diff()

	got := map[string]ResourceChange{}
	for _, r := range d.Resources {
		got[resourceKey(r.Type, r.Title)] = r
	}
	if len(got) != 4 {
		t.Fatalf("changed = %+v", d.Resources)
	}
	service := got["Service[web]"].Params
	if len(service) != 1 || service[0].Old != "running" || service[0].New != "stopped" {
		t.Errorf("service = %+v", service)
	}
	content := got["File[/etc/app.conf]"].Params
	want := []Line{{Kind: "-", Text: "port=80"}, {Kind: "+", Text: "port=8080"}}
	if len(content) != 1 || !reflect.DeepEqual(content[0].Lines, want) {
		t.Errorf("content = %+v, want only the changed line", content)
	}
	for _, key := range []string{"User[app]", "Class[Web]"} {
		if p := got[key].Params; len(p) != 1 || !p[0].Hidden || p[0].Old != nil || p[0].New != nil {
			t.Errorf("%s = %+v, want a hidden change", key, p)
		}
	}
	if c.EnvironmentOnly != 1 {
		t.Errorf("EnvironmentOnly = %d, want the notify that prints $environment", c.EnvironmentOnly)
	}
	if len(c.Served) != 3 {
		t.Errorf("served = %+v", c.Served)
	}
	raw, _, _ := d.Encode()
	if strings.Contains(string(raw), "feat-hidden") || strings.Contains(string(raw), "prod-hidden") {
		t.Error("a password is in the difference")
	}
}

func TestCompare_SameCodeIsUnchanged(t *testing.T) {
	base := recorded(t, "cat-production.json")
	if c := Compare(base, recorded(t, "cat-production.json"), nil); c.Changed() || c.EnvironmentOnly != 0 {
		t.Errorf("a catalog differs from itself: %+v", c.Diff())
	}
}

func TestCompare_Cases(t *testing.T) {
	cases := []struct {
		name string
		a, b *taskcatalog.Catalog
		want string // the difference as JSON
	}{
		{"added resource with its parameters",
			cat("p"), cat("c", res("Package", "nginx", params{"ensure": "1.2", "tag": "x"})),
			`{"resources":[{"type":"Package","title":"nginx","change":"added","params":[{"name":"ensure","change":"added","new":"1.2"}]}]}`},
		{"removed resource",
			cat("p", res("Package", "nginx", nil)), cat("c"),
			`{"resources":[{"type":"Package","title":"nginx","change":"removed"}]}`},
		{"parameter added, and one removed",
			cat("p", res("S", "a", params{"x": true})), cat("c", res("S", "a", params{"y": false})),
			`{"resources":[{"type":"S","title":"a","change":"changed","params":[{"name":"x","change":"removed","old":true},{"name":"y","change":"added","new":false}]}]}`},
		{"tags do not count",
			cat("p", res("S", "a", params{"tag": "x"})), cat("c", res("S", "a", params{"tag": "y"})), `{}`},
		{"relationships are sets",
			cat("p", res("S", "a", params{"before": "S[b]", "require": []any{"S[c]", "S[d]"}})),
			cat("c", res("S", "a", params{"before": []any{"S[b]"}, "require": []any{"S[d]", "S[c]"}})), `{}`},
		{"a list otherwise has an order",
			cat("p", res("S", "a", params{"x": []any{"1", "2"}})), cat("c", res("S", "a", params{"x": []any{"2", "1"}})),
			`{"resources":[{"type":"S","title":"a","change":"changed","params":[{"name":"x","change":"changed","old":["1","2"],"new":["2","1"]}]}]}`},
		{"numbers and strings differ",
			cat("p", res("S", "a", params{"x": json.Number("1")})), cat("c", res("S", "a", params{"x": "1"})),
			`{"resources":[{"type":"S","title":"a","change":"changed","params":[{"name":"x","change":"changed","old":1,"new":"1"}]}]}`},
		{"the environment's own name",
			cat("prod", res("S", "a", params{"x": "/e/prod/m production", "y": params{"z": []any{"prod"}}}), res("File", "/x/prod", nil)),
			cat("production", res("S", "a", params{"x": "/e/production/m production", "y": params{"z": []any{"production"}}}), res("File", "/x/production", nil)), `{}`},
		{"the environment's name and something else",
			cat("prod", res("S", "a", params{"x": "prod 1"})), cat("dev", res("S", "a", params{"x": "dev 2"})),
			`{"resources":[{"type":"S","title":"a","change":"changed","params":[{"name":"x","change":"changed","old":"prod 1","new":"dev 2"}]}]}`},
		{"exported",
			cat("p", res("S", "a", nil)), cat("c", taskcatalog.Resource{Type: "S", Title: "a", Exported: true}),
			`{"resources":[{"type":"S","title":"a","exported":true,"change":"changed","params":[{"name":"exported","change":"changed","old":false,"new":true}]}]}`},
		{"binary data is not shown",
			cat("p", res("S", "a", params{"x": params{"__ptype": "Binary", "__pvalue": "aGk="}})),
			cat("c", res("S", "a", params{"x": params{"__ptype": "Binary", "__pvalue": "aGs="}})),
			`{"resources":[{"type":"S","title":"a","change":"changed","params":[{"name":"x","change":"changed","large":true}]}]}`},
		{"too large to show",
			cat("p", res("S", "a", params{"x": "1"})), cat("c", res("S", "a", params{"x": strings.Repeat("y", maxValue+1)})),
			`{"resources":[{"type":"S","title":"a","change":"changed","params":[{"name":"x","change":"changed","large":true}]}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, got := diffOf(t, tc.a, tc.b); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestCompare_Containment(t *testing.T) {
	a := cat("p", res("Class", "A", nil), res("Class", "B", nil), res("S", "x", nil), res("S", "y", params{"v": "1"}))
	b := cat("c", res("Class", "A", nil), res("Class", "B", nil), res("S", "x", nil), res("S", "y", params{"v": "2"}))
	a.Edges = []taskcatalog.Edge{{Source: "Class[A]", Target: "S[x]"}, {Source: "Class[A]", Target: "S[y]"}}
	b.Edges = []taskcatalog.Edge{{Source: "Class[B]", Target: "S[x]"}, {Source: "Class[B]", Target: "S[y]"}}
	d, raw := diffOf(t, a, b)
	if len(d.Resources) != 2 || d.Resources[0].ContainedIn == nil || d.Resources[0].ContainedIn.New[0] != "Class[B]" {
		t.Errorf("x moved from A to B: %s", raw)
	}
	if d.Resources[1].ContainedIn != nil {
		t.Errorf("y changed otherwise, so its move is not listed: %s", raw)
	}
}

func TestCompare_Contents(t *testing.T) {
	file := func(source any) *taskcatalog.Catalog {
		return cat("p", res("File", "/etc/motd", params{"source": source}))
	}
	c := Compare(file("puppet:///modules/web/motd"), file([]any{"puppet:///modules/web/motd", "puppet://other/modules/x"}), nil)
	if len(c.Served) != 1 || !reflect.DeepEqual(c.Served[0].Candidate, []string{"modules/web/motd"}) {
		t.Fatalf("served = %+v", c.Served)
	}
	same := Compare(file("puppet:///modules/web/motd"), file("puppet:///modules/web/motd"), nil)
	if same.Changed() {
		t.Error("nothing is changed until the contents are found to differ")
	}
	same.Contents(same.Served[0], ChangeChanged)
	if d := same.Diff(); len(d.Resources) != 1 || d.Resources[0].Contents != ChangeChanged {
		t.Errorf("diff = %+v", d)
	}
	gone := cat("p", res("File", "/x", params{"source": "puppet:///modules/a/b", "ensure": "absent"}))
	if c := Compare(gone, gone, nil); len(c.Served) != 0 {
		t.Error("an absent file's contents do not matter")
	}
}

func TestFindUnstable(t *testing.T) {
	a := cat("p", res("N", "r", params{"m": "1", "k": "same"}), res("N", "s", params{"q": "1"}))
	b := cat("p", res("N", "r", params{"m": "2", "k": "same"}), res("N", "s", params{"w": "1"}))
	got := FindUnstable(a, b)
	want := []Unstable{{"N", "r", "m"}, {"N", "s", "q"}, {"N", "s", "w"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	marks := map[Unstable]bool{}
	for _, u := range got {
		marks[u] = true
	}
	if Compare(a, b, marks).Changed() {
		t.Error("an unstable parameter counts as a change")
	}
}

// The changed lines turn one text into the other, whatever the texts.
func TestDiffLines_Random(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	text := func() []string {
		out := make([]string, r.Intn(12))
		for i := range out {
			out[i] = fmt.Sprint(r.Intn(4))
		}
		return out
	}
	lcs := func(a, b []string) int {
		m := make([][]int, len(a)+1)
		for i := range m {
			m[i] = make([]int, len(b)+1)
		}
		for i := range a {
			for j := range b {
				if a[i] == b[j] {
					m[i+1][j+1] = m[i][j] + 1
				} else {
					m[i+1][j+1] = max(m[i][j+1], m[i+1][j])
				}
			}
		}
		return m[len(a)][len(b)]
	}
	for range 5000 {
		a, b := text(), text()
		join := func(l []string) string {
			if len(l) == 0 {
				return ""
			}
			return strings.Join(l, "\n") + "\n"
		}
		removed, added := 0, 0
		counts := map[string]int{}
		for _, l := range diffLines(join(a), join(b)) {
			switch l.Kind {
			case lineRemoved:
				removed++
				counts[l.Text]--
			case lineAdded:
				added++
				counts[l.Text]++
			}
		}
		common := lcs(a, b)
		if removed != len(a)-common || added != len(b)-common {
			t.Fatalf("%v -> %v: -%d +%d, want -%d +%d", a, b, removed, added, len(a)-common, len(b)-common)
		}
		for _, l := range a {
			counts[l]++
		}
		for _, l := range b {
			counts[l]--
		}
		for l, n := range counts {
			if n != 0 {
				t.Fatalf("%v -> %v: line %q off by %d", a, b, l, n)
			}
		}
	}
	if got := diffLines("a\n", "a"); len(got) != 2 {
		t.Errorf("a missing last newline is a change: %+v", got)
	}
}

func TestSecretsNeverShown(t *testing.T) {
	// Every secret contains "s3cr"; none may be in what is stored.
	sides := func(n string) *taskcatalog.Catalog {
		pem := "-----BEGIN RSA PRIVATE KEY-----\nMIIs3cr" + n + "\nline2s3cr\n-----END RSA PRIVATE KEY-----"
		return cat("env"+n,
			res("User", "app", params{"password": "s3cr-user" + n}, "password"),
			res("Class", "Db", params{"root_password": "s3cr-root" + n, "options": params{"api_token": "s3cr-tok" + n, "port": n}}),
			res("Nested", "list", params{"items": []any{params{"__ptype": "Sensitive", "__pvalue": "s3cr-nest" + n}, n}}),
			res("File", "/etc/a", params{"content": "port=" + n + "\nuser s3cr-user" + n + "\ndb_password = s3cr-plain" + n + "\n\"secret\": \"s3cr-json" + n + "\"\nrequirepass  x\npassword s3cr-spaced" + n + "\nurl=pg://u:s3cr-url" + n + "@h/d\n" + pem + "\n"}),
			res("File", "/etc/key", params{"content": pem}),
			res("Exec", "run s3cr-root"+n, params{"command": "mysql --password=s3cr-cmd" + n + " -e x"}),
			res("Exec", "same", params{"command": "login s3cr-user" + n}),
			res("File", "/etc/marked", params{"content": params{"a": "s3cr-map" + n}}, "content"),
			res("Only"+n, "x", params{"token": "s3cr-only" + n, "url": "https://u:s3cr-only-url" + n + "@h", "note": "s3cr-root" + n}),
		)
	}
	d, raw := diffOf(t, sides("1"), sides("2"))
	if strings.Contains(raw, "s3cr") {
		t.Errorf("a secret is shown:\n%s", raw)
	}
	byKey := map[string]ResourceChange{}
	for _, r := range d.Resources {
		byKey[resourceKey(r.Type, r.Title)] = r
	}
	// Hidden, and still known to have changed.
	for _, key := range []string{"User[app]", "Exec[same]", "File[/etc/marked]", "File[/etc/key]"} {
		if p := byKey[key].Params; len(p) != 1 || !p[0].Hidden {
			t.Errorf("%s = %+v, want hidden", key, p)
		}
	}
	// What is no secret beside one is still shown.
	if !strings.Contains(raw, "port=2") || !strings.Contains(raw, "db_password = [hidden]") {
		t.Errorf("the rest of the file is lost: %s", raw)
	}
	failed := FailureDiff("cannot use s3cr-user1: password => 's3cr-x', password must be long", sides("1"))
	if strings.Contains(failed.Error, "s3cr") || !strings.Contains(failed.Error, "cannot use") {
		t.Errorf("message = %q", failed.Error)
	}
	if got := FailureDiff("Class[Db]: password must be long", nil).Error; got != "Class[Db]: password must be long" {
		t.Errorf("an ordinary message was changed: %q", got)
	}
	shown := Show([]Unstable{{Type: "Exec", Title: "run s3cr-root1"}}, sides("1"))
	if strings.Contains(shown[0].Title, "s3cr") {
		t.Error("a secret is in an unstable parameter's title")
	}
}
