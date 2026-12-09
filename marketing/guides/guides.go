// Package guides loads and renders the site's step-by-step guides.
//
// A guide is a Markdown file under marketing/guides/<section>/<slug>.md
// with a short front matter block. This package is the only Markdown
// implementation in the tree, and it has exactly two callers:
// marketing/gen, which renders guides into pages, and frontend/i18n,
// which extracts their translatable text. Both go through Render, so the
// strings offered to translators are, by construction, the strings the
// site later looks up - see Messages and Key.
//
// Build-time only. Nothing here is part of any shipped binary, and a
// test in internal/demodata asserts that.
package guides

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// N_ marks a string for extraction without translating it here. The
// extractor finds N_("...") in any .go file under a source root, which
// is how labels this package puts into rendered pages - callout
// headings, the code block's copy labels, section titles - reach the
// catalogues.
func N_(s string) string { return s }

// PartialsDir is the directory, relative to the guides root, holding
// fragments included into more than one guide. It is not a section and
// its files are not guides.
const PartialsDir = "_partials"

// SectionDef is one group of guides, in the order the site lists them.
type SectionDef struct {
	// Name is the directory under the guides root, and the anchor the
	// guides landing page gives the section.
	Name string
	// Title is the section's heading.
	Title string
}

// Sections is the guide set's fixed organization. A directory under the
// guides root that is not listed here is an error rather than a silently
// unlisted section.
var Sections = []SectionDef{
	{Name: "install", Title: N_("Install")},
	{Name: "nodes", Title: N_("Nodes")},
	{Name: "scale", Title: N_("Scale")},
	{Name: "use", Title: N_("Use")},
	{Name: "operate", Title: N_("Operate")},
}

// TaskGroups is the task set's fixed organization: one group per kind of
// administrator work, in the order the Tasks landing page lists them.
// Like Sections, a directory under the tasks root that is not listed
// here is an error.
var TaskGroups = []SectionDef{
	{Name: "access", Title: N_("Access")},
	{Name: "code", Title: N_("Code")},
	{Name: "classification", Title: N_("Classification")},
	{Name: "nodes", Title: N_("Nodes")},
	{Name: "jobs", Title: N_("Jobs")},
	{Name: "security", Title: N_("Patching and security")},
	{Name: "platform", Title: N_("Platform")},
}

// Days are the deployment stages a task is tagged with, indexed by the
// day number in its front matter. Label is the badge text; Description
// heads the day's list on the Tasks landing page.
var Days = []struct {
	Label, Description string
}{
	{N_("Day 0"), N_("Set the console up after installing it, before nodes or people depend on it.")},
	{N_("Day 1"), N_("Bring nodes, code and teams on board.")},
	{N_("Day 2"), N_("Run it: routine change, troubleshooting, recovery and upgrades.")},
}

// Meta is a guide's front matter.
type Meta struct {
	Title   string
	Summary string
	// Order sorts guides within their section, ascending.
	Order int

	// The keys below are for tasks only; a guide carrying one is an
	// error (see LoadTasks and Load).

	// Day is the task's deployment day, an index into Days. HasDay
	// tells "day: 0" from no day at all.
	Day    int
	HasDay bool
	// See names, by slug, an existing guide that already is this task's
	// whole procedure. The task is then listed, not written: its body
	// must be empty and it links to that guide.
	See string
	// Uses names, by slug, the guides the task relies on for
	// background. They are listed on the task's page, and each guide
	// lists the tasks that use it.
	Uses []string
}

// Guide is one guide's identity and metadata.
type Guide struct {
	// Section is the SectionDef.Name the guide belongs to.
	Section string
	// Slug is the file name without its extension. Guide pages are
	// published flat, at guides/<slug>.html, so slugs are unique across
	// the whole guide set.
	Slug string
	// Path is the source file.
	Path string
	Meta

	// Task marks a page from the tasks tree, published under tasks/.
	Task bool
	// SeeGuide is the guide a listed task (Meta.See) points at.
	SeeGuide *Guide
	// Background is Meta.Uses resolved: the guides a task relies on.
	Background []*Guide
	// UsedBy is, on a guide, every task whose Uses names it.
	UsedBy []*Guide
}

// PageName is the guide's output path relative to the site root. A
// listed task has no page of its own, so its name is its guide's.
func (g *Guide) PageName() string {
	if g.SeeGuide != nil {
		return g.SeeGuide.PageName()
	}
	if g.Task {
		return "tasks/" + g.Slug + ".html"
	}
	return "guides/" + g.Slug + ".html"
}

// Listed reports whether the task is listed rather than written - it
// has no page of its own.
func (g *Guide) Listed() bool { return g.See != "" }

// DayLabel is the task's day as its badge shows it ("Day 2"), or "" for
// a guide.
func (g *Guide) DayLabel() string {
	if !g.Task {
		return ""
	}
	return Days[g.Day].Label
}

// Section is a SectionDef with the guides found in it.
type Section struct {
	SectionDef
	Guides []*Guide
}

// Load finds every guide under root, grouped by section in Sections
// order, each section's guides in Order order. A section with no guides
// is omitted. A guide carrying a task-only front matter key is refused.
func Load(root string) ([]Section, error) {
	secs, err := load(root, Sections, "guide section", false)
	if err != nil {
		return nil, err
	}
	for _, sec := range secs {
		for _, g := range sec.Guides {
			if g.HasDay || g.See != "" || len(g.Uses) > 0 {
				return nil, fmt.Errorf("%s: day, see and guides are for tasks, not guides", g.Path)
			}
		}
	}
	return secs, nil
}

// LoadTasks finds every task under root, grouped by TaskGroups, and
// checks it against the guide set: every task has a day, a listed task
// (see) has no body and names a guide that exists, every guide a task
// uses exists, and no task shares a slug with a guide - pages link to
// each other by slug, so one name must mean one page.
//
// It also fills each guide's UsedBy, so guides must be the sections
// Load returned for the same build.
func LoadTasks(root string, guideSecs []Section) ([]Section, error) {
	secs, err := load(root, TaskGroups, "task group", true)
	if err != nil {
		return nil, err
	}
	guidesBySlug := map[string]*Guide{}
	for _, sec := range guideSecs {
		for _, g := range sec.Guides {
			guidesBySlug[g.Slug] = g
		}
	}
	for _, sec := range secs {
		for _, t := range sec.Guides {
			if !t.HasDay {
				return nil, fmt.Errorf("%s: a task needs a day (day: 0, 1 or 2)", t.Path)
			}
			if g, dup := guidesBySlug[t.Slug]; dup {
				return nil, fmt.Errorf("%s: slug %q is also the guide %s; tasks and guides link by slug, so it must be unique across both", t.Path, t.Slug, g.Path)
			}
			if t.See != "" {
				g, ok := guidesBySlug[t.See]
				if !ok {
					return nil, fmt.Errorf("%s: see: %q is not a guide", t.Path, t.See)
				}
				_, body, err := readFile(t.Path)
				if err != nil {
					return nil, err
				}
				if strings.TrimSpace(string(body)) != "" {
					return nil, fmt.Errorf("%s: a listed task (see: %s) has no body of its own - its procedure is the guide's", t.Path, t.See)
				}
				t.SeeGuide = g
			}
			for _, slug := range t.Uses {
				g, ok := guidesBySlug[slug]
				if !ok {
					return nil, fmt.Errorf("%s: guides: %q is not a guide", t.Path, slug)
				}
				t.Background = append(t.Background, g)
				g.UsedBy = append(g.UsedBy, t)
			}
		}
	}
	return secs, nil
}

// load reads one tree: root holds a directory per group in defs, and
// every other directory is an error (kind names a group in that error).
func load(root string, defs []SectionDef, kind string, tasks bool) ([]Section, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read %s root: %w", kind, err)
	}
	// testdata holds this package's own test fixtures, which live beside
	// the real guides.
	known := map[string]bool{PartialsDir: true, "testdata": true}
	for _, s := range defs {
		known[s.Name] = true
	}
	for _, e := range entries {
		if e.IsDir() && !known[e.Name()] {
			return nil, fmt.Errorf("%s: directory %q is not a %s (%s)",
				root, e.Name(), kind, groupNames(defs))
		}
	}

	slugs := map[string]string{}
	var out []Section
	for _, def := range defs {
		files, err := filepath.Glob(filepath.Join(root, def.Name, "*.md"))
		if err != nil {
			return nil, err
		}
		sec := Section{SectionDef: def}
		for _, path := range files {
			meta, _, err := readFile(path)
			if err != nil {
				return nil, err
			}
			slug := strings.TrimSuffix(filepath.Base(path), ".md")
			if prev, dup := slugs[slug]; dup {
				return nil, fmt.Errorf("%s: slug %q is also used by %s; pages are published flat, so slugs must be unique", path, slug, prev)
			}
			slugs[slug] = path
			sec.Guides = append(sec.Guides, &Guide{Section: def.Name, Slug: slug, Path: path, Meta: meta, Task: tasks})
		}
		sort.SliceStable(sec.Guides, func(i, j int) bool {
			if sec.Guides[i].Order != sec.Guides[j].Order {
				return sec.Guides[i].Order < sec.Guides[j].Order
			}
			return sec.Guides[i].Slug < sec.Guides[j].Slug
		})
		if len(sec.Guides) > 0 {
			out = append(out, sec)
		}
	}
	return out, nil
}

func groupNames(defs []SectionDef) string {
	names := make([]string, len(defs))
	for i, s := range defs {
		names[i] = s.Name
	}
	return strings.Join(names, ", ")
}

// PartialsRoot is the directory whose _partials a tree's includes
// resolve against: the tree's own when it has one, otherwise the guides
// tree beside it. The tasks tree has none of its own, so a task and a
// guide include the very same fragment, and a fix to it reaches both.
func PartialsRoot(root string) string {
	if fi, err := os.Stat(filepath.Join(root, PartialsDir)); err == nil && fi.IsDir() {
		return root
	}
	return filepath.Join(filepath.Dir(root), "guides")
}

// readFile splits a guide into its front matter and body. The body is
// returned with its line numbers intact relative to the file: front
// matter lines are blanked rather than removed, so a line reported
// against the body is a line in the file.
func readFile(path string) (Meta, []byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Meta{}, nil, err
	}
	return parseFrontMatter(path, data)
}

// parseFrontMatter reads a leading block of "key: value" lines between
// two "---" lines. Only title, summary and order are accepted, plus a
// task's day, see and guides; anything else is an error, so a misspelt
// key cannot quietly do nothing.
func parseFrontMatter(path string, data []byte) (Meta, []byte, error) {
	var meta Meta
	lines := strings.SplitAfter(string(data), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return meta, nil, fmt.Errorf("%s:1: a guide must start with front matter (---)", path)
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return meta, nil, fmt.Errorf("%s:%d: front matter line is not key: value", path, i+1)
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "title":
			meta.Title = value
		case "summary":
			meta.Summary = value
		case "order":
			n, err := strconv.Atoi(value)
			if err != nil {
				return meta, nil, fmt.Errorf("%s:%d: order must be a number", path, i+1)
			}
			meta.Order = n
		case "day":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || n >= len(Days) {
				return meta, nil, fmt.Errorf("%s:%d: day must be 0, 1 or 2", path, i+1)
			}
			meta.Day, meta.HasDay = n, true
		case "see":
			if value == "" {
				return meta, nil, fmt.Errorf("%s:%d: see names a guide by slug", path, i+1)
			}
			meta.See = value
		case "guides":
			for _, slug := range strings.Split(value, ",") {
				if slug = strings.TrimSpace(slug); slug != "" {
					meta.Uses = append(meta.Uses, slug)
				}
			}
		default:
			return meta, nil, fmt.Errorf("%s:%d: unknown front matter key %q (title, summary, order; tasks also day, see, guides)", path, i+1, key)
		}
	}
	if end < 0 {
		return meta, nil, fmt.Errorf("%s: front matter is not closed with ---", path)
	}
	if meta.Title == "" || meta.Summary == "" {
		return meta, nil, fmt.Errorf("%s: front matter needs both title and summary", path)
	}

	var body bytes.Buffer
	for i, l := range lines {
		if i <= end {
			// Keep the line count, drop the content.
			if strings.HasSuffix(l, "\n") {
				body.WriteByte('\n')
			}
			continue
		}
		body.WriteString(l)
	}
	return meta, body.Bytes(), nil
}

// origin is where one line of an expanded guide came from.
type origin struct {
	file string
	line int
}

// includePrefix and includeSuffix delimit the include directive. An
// HTML comment, so it is invisible when the file is viewed on GitHub and
// cannot be mistaken for content.
const (
	includePrefix = "<!-- include:"
	includeSuffix = "-->"
)

// expand replaces every include directive in body with the named
// partial, recursively, returning the expanded text and, for each of its
// lines, where that line came from.
func expand(root, file string, body []byte, stack []string) ([]byte, []origin, error) {
	for _, s := range stack {
		if s == file {
			return nil, nil, fmt.Errorf("%s: include cycle: %s -> %s", file, strings.Join(stack, " -> "), file)
		}
	}
	stack = append(stack, file)

	var out bytes.Buffer
	var origins []origin
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, includePrefix) && strings.HasSuffix(trimmed, includeSuffix) {
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, includePrefix), includeSuffix))
			if name == "" || strings.ContainsAny(name, `/\`) || !strings.HasSuffix(name, ".md") {
				return nil, nil, fmt.Errorf("%s:%d: include names a file in %s, like <!-- include: name.md -->", file, n, PartialsDir)
			}
			path := filepath.Join(PartialsRoot(root), PartialsDir, name)
			partial, err := os.ReadFile(path)
			if err != nil {
				return nil, nil, fmt.Errorf("%s:%d: include %s: %w", file, n, name, err)
			}
			text, o, err := expand(root, path, partial, stack)
			if err != nil {
				return nil, nil, err
			}
			out.Write(text)
			if len(text) > 0 && text[len(text)-1] != '\n' {
				out.WriteByte('\n')
			}
			origins = append(origins, o...)
			continue
		}
		out.WriteString(line)
		out.WriteByte('\n')
		origins = append(origins, origin{file: file, line: n})
	}
	if err := sc.Err(); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	return out.Bytes(), origins, nil
}
