package guides

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// taskSite lays out a guides tree and a tasks tree side by side, as the
// site keeps them (marketing/guides and marketing/tasks), and returns
// both roots. files are paths under that shared parent.
func taskSite(t *testing.T, files map[string]string) (guidesRoot, tasksRoot string) {
	t.Helper()
	parent := t.TempDir()
	base := map[string]string{
		"guides/use/deploy-code.md":            "---\ntitle: Deploy code\nsummary: S\n---\nx\n",
		"guides/operate/failover.md":           "---\ntitle: Fail over\nsummary: S\n---\nx\n",
		"guides/_partials/check.md":            "Check it answers.\n",
		"tasks/code/connect-repo.md":           "---\ntitle: Connect a repo\nsummary: S\nday: 0\norder: 1\nguides: deploy-code\n---\nx\n",
		"tasks/code/fix-deploy.md":             "---\ntitle: Fix a deploy\nsummary: S\nday: 2\norder: 2\nguides: deploy-code\n---\nx\n",
		"tasks/access/set-up-roles.md":         "---\ntitle: Set up roles\nsummary: S\nday: 0\n---\nx\n",
		"tasks/platform/fail-over-database.md": "---\ntitle: Fail over\nsummary: S\nday: 2\nsee: failover\n---\n",
	}
	for k, v := range files {
		if v == "" {
			delete(base, k)
			continue
		}
		base[k] = v
	}
	for rel, body := range base {
		writeFile(t, filepath.Join(parent, rel), body)
	}
	return filepath.Join(parent, "guides"), filepath.Join(parent, "tasks")
}

func loadBoth(t *testing.T, guidesRoot, tasksRoot string) ([]Section, []Section, error) {
	t.Helper()
	g, err := Load(guidesRoot)
	if err != nil {
		t.Fatalf("Load guides: %v", err)
	}
	tasks, err := LoadTasks(tasksRoot, g)
	return g, tasks, err
}

func TestLoadTasks_GroupsOrderAndLinks(t *testing.T) {
	guidesRoot, tasksRoot := taskSite(t, nil)
	gs, ts, err := loadBoth(t, guidesRoot, tasksRoot)
	if err != nil {
		t.Fatalf("LoadTasks: %v", err)
	}

	var got []string
	for _, s := range ts {
		for _, task := range s.Guides {
			got = append(got, s.Name+"/"+task.Slug)
		}
	}
	// TaskGroups order (access before code before platform), then order.
	want := []string{"access/set-up-roles", "code/connect-repo", "code/fix-deploy", "platform/fail-over-database"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tasks = %v, want %v", got, want)
	}

	connect := ts[1].Guides[0]
	if !connect.Task || connect.PageName() != "tasks/connect-repo.html" || connect.DayLabel() != "Day 0" {
		t.Errorf("connect-repo: task=%v page=%s day=%q", connect.Task, connect.PageName(), connect.DayLabel())
	}
	if len(connect.Background) != 1 || connect.Background[0].Slug != "deploy-code" {
		t.Errorf("connect-repo background = %v", connect.Background)
	}

	// A listed task opens its guide and has no page of its own.
	failover := ts[2].Guides[0]
	if !failover.Listed() || failover.PageName() != "guides/failover.html" {
		t.Errorf("listed task: listed=%v page=%s", failover.Listed(), failover.PageName())
	}

	// The guide lists the tasks that use it, derived from the tasks.
	var deploy *Guide
	for _, s := range gs {
		for _, g := range s.Guides {
			if g.Slug == "deploy-code" {
				deploy = g
			}
		}
	}
	var usedBy []string
	for _, task := range deploy.UsedBy {
		usedBy = append(usedBy, task.Slug)
	}
	if !reflect.DeepEqual(usedBy, []string{"connect-repo", "fix-deploy"}) {
		t.Errorf("deploy-code UsedBy = %v", usedBy)
	}
	if deploy.DayLabel() != "" {
		t.Errorf("a guide has a day label: %q", deploy.DayLabel())
	}
}

func TestLoadTasks_Refusals(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"unknown group": {
			map[string]string{"tasks/misc/a.md": "---\ntitle: T\nsummary: S\nday: 1\n---\nx\n"},
			`"misc" is not a task group`,
		},
		"missing day": {
			map[string]string{"tasks/code/a.md": "---\ntitle: T\nsummary: S\n---\nx\n"},
			"needs a day",
		},
		"day out of range": {
			map[string]string{"tasks/code/a.md": "---\ntitle: T\nsummary: S\nday: 3\n---\nx\n"},
			"day must be 0, 1 or 2",
		},
		"day not a number": {
			map[string]string{"tasks/code/a.md": "---\ntitle: T\nsummary: S\nday: two\n---\nx\n"},
			"day must be 0, 1 or 2",
		},
		"see names no guide": {
			map[string]string{"tasks/code/a.md": "---\ntitle: T\nsummary: S\nday: 1\nsee: nope\n---\n"},
			`see: "nope" is not a guide`,
		},
		"see with a body": {
			map[string]string{"tasks/code/a.md": "---\ntitle: T\nsummary: S\nday: 1\nsee: failover\n---\nSteps.\n"},
			"has no body of its own",
		},
		"uses an unknown guide": {
			map[string]string{"tasks/code/a.md": "---\ntitle: T\nsummary: S\nday: 1\nguides: deploy-code, nope\n---\nx\n"},
			`guides: "nope" is not a guide`,
		},
		"slug shared with a guide": {
			map[string]string{"tasks/code/deploy-code.md": "---\ntitle: T\nsummary: S\nday: 1\n---\nx\n"},
			"unique across both",
		},
		"slug repeated across groups": {
			map[string]string{"tasks/nodes/connect-repo.md": "---\ntitle: T\nsummary: S\nday: 1\n---\nx\n"},
			"slugs must be unique",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			guidesRoot, tasksRoot := taskSite(t, tc.files)
			_, _, err := loadBoth(t, guidesRoot, tasksRoot)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one containing %q", err, tc.want)
			}
			if !strings.Contains(err.Error(), tasksRoot) {
				t.Errorf("error does not name the file: %v", err)
			}
		})
	}
}

// The task-only keys are refused on a guide, so a guide cannot quietly
// become half a task.
func TestLoad_GuideRefusesTaskKeys(t *testing.T) {
	for _, key := range []string{"day: 1", "see: x", "guides: x"} {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "use", "a.md"), "---\ntitle: T\nsummary: S\n"+key+"\n---\nx\n")
		if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "for tasks, not guides") {
			t.Errorf("%s on a guide: err = %v", key, err)
		}
	}
}

// A task has no partials of its own: it includes the guides' fragments,
// so one fix reaches both.
func TestTask_IncludesAGuidePartial(t *testing.T) {
	_, tasksRoot := taskSite(t, map[string]string{
		"tasks/code/connect-repo.md": "---\ntitle: Connect a repo\nsummary: S\nday: 0\n---\n<!-- include: check.md -->\n",
	})
	task := &Guide{Path: filepath.Join(tasksRoot, "code", "connect-repo.md"), Task: true}
	r, err := Render(tasksRoot, task, Options{})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(r.HTML, "Check it answers.") {
		t.Errorf("the guide partial was not rendered into the task:\n%s", r.HTML)
	}

	msgs, err := Messages(tasksRoot, task.Path)
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	found := false
	for _, m := range msgs {
		if m.ID == "Check it answers." && strings.HasSuffix(m.File, filepath.Join("guides", "_partials", "check.md")) {
			found = true
		}
	}
	if !found {
		t.Errorf("the partial's message is not attributed to the guide partial: %+v", msgs)
	}
}
