## Purpose

Administrator task pages on the public site: one job per page, written as a
complete procedure, grouped by the kind of work and tagged by where the
deployment is in its life (Day 0, Day 1, Day 2), so an administrator can
find and finish a specific job without assembling it from the reference
guides.

## ADDED Requirements

### Requirement: One task per page
The site SHALL publish a Tasks area in which each page covers exactly one
administrator job, start to finish. A task page SHALL NOT require the
reader to follow steps on another page to complete the job; it MAY link
elsewhere for background.

#### Scenario: Completing a task from its page alone
- **WHEN** an administrator follows a task page's steps in order
- **THEN** the job is done when the last step is, without following
  steps on any other page

#### Scenario: Background lives in the guides
- **WHEN** a task step depends on a concept the reference guides explain,
  such as how node group rules match
- **THEN** the task links to that guide rather than repeating the
  explanation

### Requirement: Task page structure
Every task page SHALL state, in this order: what the job achieves; what
the reader needs before starting (access, permissions, settings, other
completed tasks); the ordered steps; how to confirm the job worked; and,
where the job can fail or be undone, what to do then.

#### Scenario: Prerequisites before steps
- **WHEN** a task needs a permission or a setting the reader may lack
- **THEN** the page names it before the first step, not at the step that
  fails without it

#### Scenario: Ending with a check
- **WHEN** a reader finishes the steps of any task
- **THEN** the page tells them how to confirm the outcome, such as what
  the console shows or what a command prints

### Requirement: Tasks are grouped by task type
Tasks SHALL be grouped by the kind of work. The groups SHALL be a fixed,
ordered set defined by the site, and every task SHALL belong to exactly
one. A task in an unknown group SHALL fail the build, naming the task.

#### Scenario: Unknown group
- **WHEN** a task source sits in a group the site does not define
- **THEN** the build fails and names the task and the defined groups

### Requirement: Tasks are tagged by day
Every task SHALL carry exactly one of Day 0 (configuring the console after
installation, before nodes or people depend on it), Day 1 (bringing
nodes, code and teams on board) or Day 2 (routine change,
troubleshooting, recovery and upgrades). Each task page SHALL show its
day. A missing or unknown day SHALL fail the build.

#### Scenario: Day shown on the page
- **WHEN** a reader opens a Day 2 task
- **THEN** the page shows that it is a Day 2 task

#### Scenario: Missing day
- **WHEN** a task source has no day, or a day other than 0, 1 or 2
- **THEN** the build fails and names the task

### Requirement: Tasks landing page
The Tasks area SHALL have a landing page that lists every task under its
group, with each task's title, summary and day, and that also lets a
reader see the tasks of one day across all groups.

#### Scenario: Finding Day 0 work
- **WHEN** an administrator who has just installed the console opens the
  Tasks landing page
- **THEN** they can see every Day 0 task, across all groups, without
  opening each group

### Requirement: Existing single-task guides are listed, not copied
Where an existing guide already is a complete single-task procedure, the
Tasks area SHALL list it under its group and day and link to that guide,
and SHALL NOT carry a second copy of its steps.

#### Scenario: Database failover
- **WHEN** a reader looks for the Day 2 task of failing over to a standby
  database
- **THEN** the Tasks area lists it and opens the existing failover guide

### Requirement: Guides and tasks link to each other
A guide SHALL list the tasks that rely on it, and those links SHALL be
derived from the tasks themselves, so a task added or removed changes the
guide's list without the guide being edited.

#### Scenario: New task appears on its guide
- **WHEN** a task that relies on the code deployment guide is added
- **THEN** the code deployment guide lists it on the next build

### Requirement: Tasks are held to the guides' checks
Task pages SHALL meet the guides' requirements for presentation,
accessibility, describing only behavior the console has, and failing the
build on a setting the console does not read or a link that does not
resolve.

#### Scenario: Broken link in a task
- **WHEN** a task links to a guide or task that does not exist
- **THEN** the build fails and names the task and the link

#### Scenario: Behavior the console lacks
- **WHEN** writing a task finds that the console cannot do a step the task
  needs
- **THEN** the task is reduced to what the console does, or not
  published, rather than describing the step as though it works

### Requirement: Tasks may ship in English first
A task page SHALL be published in every locale the site is published in.
Until a task is translated into a locale, that locale SHALL show the task
in English with the site's notice that the page is not yet translated,
and the build SHALL report each locale's task translation coverage
separately from the guides'.

#### Scenario: Untranslated task in German
- **WHEN** a German reader opens a task that has not been translated
- **THEN** the page shows in English, with the not-yet-translated notice
  at its top

#### Scenario: Coverage reported
- **WHEN** the site is built for a locale
- **THEN** the build output states how many task passages are translated
  in that locale, apart from the guides' count
