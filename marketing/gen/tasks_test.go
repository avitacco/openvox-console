package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/marketing/guides"
)

// taskFixture is a small site: two guides, a written task in Code that
// relies on one of them, a Day 0 task in Access, and a listed task in
// Platform. Tests run from marketing/, where gen's templates resolve.
func taskFixture(t *testing.T) *siteData {
	t.Helper()
	t.Chdir("..")

	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	deploy := &guides.Guide{Section: "use", Slug: "deploy-code",
		Meta: guides.Meta{Title: "Deploy code", Summary: "S"}}
	failover := &guides.Guide{Section: "operate", Slug: "postgres-failover",
		Meta: guides.Meta{Title: "Fail over", Summary: "S"}}

	fix := &guides.Guide{Section: "code", Slug: "fix-a-failed-deploy", Task: true,
		Path:       write("fix.md", "---\ntitle: Fix a failed deploy\nsummary: S\nday: 2\n---\n## Before you start\n\nYou need code:deploy.\n"),
		Meta:       guides.Meta{Title: "Fix a failed deploy", Summary: "Find why g10k failed.", Day: 2, HasDay: true, Uses: []string{"deploy-code"}},
		Background: []*guides.Guide{deploy}}
	connect := &guides.Guide{Section: "code", Slug: "connect-repo", Task: true,
		Path: write("connect.md", "---\ntitle: Connect\nsummary: S\nday: 0\n---\nSteps.\n"),
		Meta: guides.Meta{Title: "Connect a repository", Summary: "S", Day: 0, HasDay: true}}
	roles := &guides.Guide{Section: "access", Slug: "set-up-roles", Task: true,
		Meta: guides.Meta{Title: "Set up roles", Summary: "S", Day: 0, HasDay: true}}
	listed := &guides.Guide{Section: "platform", Slug: "fail-over-database", Task: true,
		Meta:     guides.Meta{Title: "Fail over to a standby database", Summary: "S", Day: 2, HasDay: true, See: "postgres-failover"},
		SeeGuide: failover}
	deploy.UsedBy = []*guides.Guide{fix}
	deploy.Path = write("deploy.md", "---\ntitle: Deploy code\nsummary: S\n---\nDeploy it.\n")

	sections := []guides.Section{
		{SectionDef: guides.Sections[3], Guides: []*guides.Guide{deploy}},
		{SectionDef: guides.Sections[4], Guides: []*guides.Guide{failover}},
	}
	tasks := []guides.Section{
		{SectionDef: guides.TaskGroups[0], Guides: []*guides.Guide{roles}},
		{SectionDef: guides.TaskGroups[1], Guides: []*guides.Guide{connect, fix}},
		{SectionDef: guides.TaskGroups[6], Guides: []*guides.Guide{listed}},
	}
	settings := map[string]bool{}
	return &siteData{sections: sections, tasks: tasks, all: sitePages(sections, tasks), settings: settings}
}

func renderFixturePage(t *testing.T, site *siteData, name string) string {
	t.Helper()
	for _, p := range site.all {
		if p.Name != name {
			continue
		}
		out, _, err := renderPage(p, site, filepath.Join("templates", "layout.html.tmpl"), "en", englishCatalogue())
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		return string(out)
	}
	t.Fatalf("no page %s in the build", name)
	return ""
}

func TestTaskPage(t *testing.T) {
	site := taskFixture(t)
	out := renderFixturePage(t, site, "tasks/fix-a-failed-deploy.html")

	for _, want := range []string{
		`<vox-badge variant="neutral">Day 2</vox-badge>`,
		// The background block, linking the guide the task relies on.
		`id="task-background"`, `href="../guides/deploy-code.html"`,
		// The sidebar: back to all tasks, then only this task's group.
		`href="../tasks/index.html"`, `heading="Code"`,
		// The series runs through the group: connect-repo comes first.
		`previous-href="../tasks/connect-repo.html"`,
		// The header marks Tasks, not Guides, as current.
		`aria-current="page" href="../tasks/index.html" slot="actions"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("task page lacks %s", want)
		}
	}
	for _, unwanted := range []string{`heading="Access"`, `heading="Platform"`, `heading="Use"`} {
		if strings.Contains(out, unwanted) {
			t.Errorf("task sidebar shows another group: %s", unwanted)
		}
	}
}

func TestGuidePageListsTasksThatUseIt(t *testing.T) {
	site := taskFixture(t)
	out := renderFixturePage(t, site, "guides/deploy-code.html")
	for _, want := range []string{`id="guide-tasks"`, `href="../tasks/fix-a-failed-deploy.html"`, `Day 2</vox-badge>`} {
		if !strings.Contains(out, want) {
			t.Errorf("guide page lacks %s", want)
		}
	}
	if strings.Contains(out, `id="task-background"`) {
		t.Error("a guide page shows a task's background block")
	}
}

func TestTasksLanding(t *testing.T) {
	site := taskFixture(t)
	out := renderFixturePage(t, site, "tasks/index.html")

	// A listed task opens its guide; it has no page of its own.
	if !strings.Contains(out, `href="../guides/postgres-failover.html"`) {
		t.Error("the listed task does not link its guide")
	}
	for _, p := range site.all {
		if p.Name == "tasks/fail-over-database.html" {
			t.Error("a listed task was given a page of its own")
		}
	}
	for _, id := range []string{`id="day-0"`, `id="day-1"`, `id="day-2"`, `id="access"`, `id="code"`, `id="platform"`} {
		if !strings.Contains(out, id) {
			t.Errorf("landing page lacks %s", id)
		}
	}
	// Day 1 has no tasks here: its list is left out, not left empty.
	day1 := out[strings.Index(out, `id="day-1"`):strings.Index(out, `id="day-2"`)]
	if strings.Contains(day1, "<ul>") {
		t.Error("an empty day rendered an empty list")
	}
}

// Within a day, tasks keep their group's order and then their own.
func TestTaskDays_Order(t *testing.T) {
	site := taskFixture(t)
	days := taskDays(site.tasks)
	var day0, day2 []string
	for _, task := range days[0].Tasks {
		day0 = append(day0, task.Slug)
	}
	for _, task := range days[2].Tasks {
		day2 = append(day2, task.Slug)
	}
	if !reflect.DeepEqual(day0, []string{"set-up-roles", "connect-repo"}) {
		t.Errorf("day 0 = %v (access before code)", day0)
	}
	if !reflect.DeepEqual(day2, []string{"fix-a-failed-deploy", "fail-over-database"}) {
		t.Errorf("day 2 = %v (code before platform)", day2)
	}
	if days[1].ID != "day-1" || days[1].Label != "Day 1" || len(days[1].Tasks) != 0 {
		t.Errorf("day 1 = %+v", days[1])
	}
}

// A feature page lists the tasks that rely on the guides it links.
func TestRelatedTasks(t *testing.T) {
	site := taskFixture(t)
	deploy := site.sections[0].Guides[0]
	got := tasksUsing([]*guides.Guide{deploy, deploy})
	if len(got) != 1 || got[0].Slug != "fix-a-failed-deploy" {
		t.Errorf("tasksUsing = %v", got)
	}
}
