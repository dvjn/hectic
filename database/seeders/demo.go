package seeders

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// demoWorkItem is a work item the demo seeds: created by `by`, walked through
// `path` (statuses, with the values each move needs), and dated `age` days
// back so days in status and history read like a real project.
type demoWorkItem struct {
	typ      string
	title    string
	desc     string
	tags     []string
	fields   map[string]any
	path     []demoMove
	age      int
	by       string
	children []demoWorkItem
}

type demoMove struct {
	to      string
	via     string
	comment string
	fields  map[string]any
}

func to(statuses ...string) []demoMove {
	out := make([]demoMove, len(statuses))
	for i, s := range statuses {
		out[i] = demoMove{to: s}
	}
	return out
}

type demo struct {
	ctx     context.Context
	project *models.Project
	people  map[string]*models.User
}

// runJobs runs the project's scheduled jobs now, as the scheduler would:
// sprints, cycles and releases move to where their dates put them.
func (d *demo) runJobs() error {
	cfg, err := actions.LoadedConfig(d.ctx, d.project)
	if err != nil {
		return err
	}
	for _, job := range cfg.Project.Jobs {
		if err := actions.RunJob(d.ctx, d.project, cfg, job); err != nil {
			return fmt.Errorf("%s: %s: %w", d.project.Key, job.Name, err)
		}
	}
	return nil
}

// box is a sprint, cycle or release from and to days from today,
// named by its config's hook.
func box(typ, from, to string, fromDay, toDay int, fields map[string]any) demoWorkItem {
	f := map[string]any{from: fromDay, to: toDay}
	for k, v := range fields {
		f[k] = v
	}
	return demoWorkItem{typ: typ, by: "priya", fields: f}
}

func (d *demo) seed(items []demoWorkItem, parent *models.WorkItem) error {
	for _, t := range items {
		if err := d.one(t, parent); err != nil {
			return fmt.Errorf("%s %q: %w", d.project.Key, t.title, err)
		}
	}
	return nil
}

func (d *demo) one(t demoWorkItem, parent *models.WorkItem) error {
	in := actions.NewWorkItem{Type: t.typ, Title: t.title, Description: t.desc, Tags: t.tags, Fields: d.ids(t.fields)}
	if parent != nil {
		in.ParentID = &parent.ID
	}
	actor := d.people[t.by]
	item, err := actions.CreateWorkItem(d.ctx, d.project, actor, in)
	if err != nil {
		return err
	}
	for _, m := range t.path {
		err := actions.TransitionWorkItem(d.ctx, d.project, actor, item, actions.Move{To: m.to, Via: m.via, Comment: m.comment, Fields: d.ids(m.fields)})
		if err != nil {
			return fmt.Errorf("→ %s: %w", m.to, err)
		}
	}
	if err := d.age(item, t.age); err != nil {
		return err
	}
	return d.seed(t.children, item)
}

// ids turns the people and work items named in field values into their ids, and
// day offsets in date fields ending in _on into dates.
func (d *demo) ids(fields map[string]any) map[string]any {
	out := map[string]any{}
	for name, v := range fields {
		if offset, ok := v.(int); ok && (strings.HasSuffix(name, "_on")) {
			v = day(d.ctx, offset)
		}
		if handle, ok := v.(person); ok {
			v = d.people[string(handle)].ID
		}
		if title, ok := v.(workItemRef); ok {
			t, err := model.Query[models.WorkItem]().WhereEq("project_id", d.project.ID).WhereEq("title", string(title)).First(d.ctx)
			if err != nil {
				panic(fmt.Sprintf("seeding %s: no work item %q", d.project.Key, title))
			}
			v = t.ID
		}
		out[name] = v
	}
	return out
}

// age moves a work item's dates and history back, keeping their order: created
// `days` ago, its last move a third of the way since.
func (d *demo) age(item *models.WorkItem, days int) error {
	if days == 0 {
		return nil
	}
	now := date.Now(d.ctx)
	created := now.Add(-time.Duration(days) * 24 * time.Hour)
	moved := now.Add(-time.Duration(days) * 16 * time.Hour)
	if _, err := db.Table("work_items").WhereEq("id", item.ID).Update(d.ctx, db.Values{
		"created_at": created, "updated_at": moved, "status_changed_at": moved,
	}); err != nil {
		return err
	}
	if _, err := db.Table("work_item_changes").WhereEq("work_item_id", item.ID).WhereEq("kind", "create").Update(d.ctx, db.Values{"created_at": created}); err != nil {
		return err
	}
	_, err := db.Table("work_item_changes").WhereEq("work_item_id", item.ID).WhereNe("kind", "create").Update(d.ctx, db.Values{"created_at": moved})
	return err
}

// person names a seeded user by handle in a user field.
type person string

// workItemRef names a work item seeded earlier, by title, in a work item field.
type workItemRef string

func day(ctx context.Context, offset int) string {
	return date.Today(ctx).AddDays(offset).String()
}

func shopDemo(ctx context.Context) []demoWorkItem {
	return []demoWorkItem{
		{typ: "story", title: "Save Multiple Shipping Addresses", tags: []string{"checkout", "accounts"}, by: "alex", age: 12,
			desc:   "Customers who ship to home and office re-enter an address every time. Let them keep several and pick one at checkout.",
			fields: map[string]any{"estimate": 5, "assignee": person("alex"), "area": "web", "due": day(ctx, 6)},
			path:   to("doing"),
			children: []demoWorkItem{
				{typ: "task", title: "Address Book Table and Model", by: "alex", age: 11, fields: map[string]any{"estimate": 2, "assignee": person("alex")}, path: to("doing", "review")},
				{typ: "task", title: "Address Picker at Checkout", by: "alex", age: 9, fields: map[string]any{"estimate": 3, "assignee": person("alex")}, path: to("doing")},
				{typ: "task", title: "Default Address in Account Settings", by: "alex", age: 9, fields: map[string]any{"estimate": 1}},
			}},
		{typ: "story", title: "Remember Last Used Payment Method", tags: []string{"payments"}, by: "priya", age: 10,
			fields: map[string]any{"estimate": 3, "assignee": person("priya"), "area": "api", "due": day(ctx, 2)},
			path:   to("doing", "review"),
			children: []demoWorkItem{
				{typ: "task", title: "Store Last Payment Method on Customer", by: "priya", age: 9, fields: map[string]any{"estimate": 2, "assignee": person("priya")}, path: append(to("doing", "review"), demoMove{to: "done", via: "approve"})},
				{typ: "task", title: "Preselect Saved Method in Checkout", by: "priya", age: 8, fields: map[string]any{"estimate": 2, "assignee": person("jordan")}, path: append(to("doing", "review"), demoMove{to: "done", via: "approve"})},
			}},
		{typ: "story", title: "Apply Discount Codes at Checkout", tags: []string{"checkout", "pricing"}, by: "alex", age: 7,
			fields: map[string]any{"estimate": 8, "area": "web"}},
		{typ: "story", title: "Show Delivery Estimate on Product Page", tags: []string{"shipping"}, by: "jordan", age: 6,
			fields: map[string]any{"estimate": 5, "assignee": person("jordan"), "area": "web"},
			path:   to("doing")},
		{typ: "story", title: "Reserve Stock During Checkout", tags: []string{"inventory", "checkout"}, by: "jordan", age: 15,
			desc:   "Two customers can buy the last item at once. Hold stock for ten minutes once checkout starts.",
			fields: map[string]any{"estimate": 8, "area": "api", "due": day(ctx, -2)},
			path:   []demoMove{{to: "doing"}, {to: "review"}, {to: "doing", via: "send_back", comment: "Holds never expire when the payment page is closed."}}},
		{typ: "story", title: "Support Cheque Payments", tags: []string{"payments"}, by: "priya", age: 20,
			fields: map[string]any{"estimate": 5, "area": "api"},
			path:   []demoMove{{to: "wontdo", fields: map[string]any{"reason": "Fewer than ten requests a year; not worth the manual reconciliation."}}}},
		{typ: "story", title: "Wishlist Sharing", tags: []string{"accounts"}, by: "jordan", age: 25,
			fields: map[string]any{"estimate": 3, "assignee": person("jordan"), "area": "web"},
			path:   append(to("doing", "review"), demoMove{to: "done", via: "approve"})},
		{typ: "story", title: "Redeem Gift Cards at Checkout", tags: []string{"payments", "promotions"}, by: "priya", age: 3,
			fields: map[string]any{"estimate": 8}},
		{typ: "bug", title: "[web] Cart Total Ignores Shipping", tags: []string{"checkout"}, by: "jordan", age: 4,
			desc:   "Steps: add one item, choose express shipping, open the cart. The total still shows standard shipping.",
			fields: map[string]any{"severity": "high", "area": "web"},
			path:   []demoMove{{to: "confirmed", via: "confirm"}, {to: "fixing", via: "start_fix", fields: map[string]any{"assignee": person("jordan")}}}},
		{typ: "bug", title: "[api] Duplicate Order Emails", by: "alex", age: 2,
			fields: map[string]any{"severity": "low", "area": "api"}},
		{typ: "bug", title: "Checkout Crashes on Empty Postcode", tags: []string{"checkout"}, by: "priya", age: 1,
			fields: map[string]any{"severity": "critical", "area": "web"},
			path:   []demoMove{{to: "confirmed", via: "confirm"}}},
		{typ: "bug", title: "Search Shows Out-of-Stock Items First", by: "jordan", age: 14,
			fields: map[string]any{"severity": "low"},
			path:   []demoMove{{to: "invalid", via: "reject", comment: "Intended: the ranking is by relevance, stock is a filter."}}},
		{typ: "bug", title: "[infra] Image CDN Times Out at Peak", tags: []string{"performance"}, by: "alex", age: 18,
			fields: map[string]any{"severity": "high", "area": "infra"},
			path:   []demoMove{{to: "confirmed", via: "confirm"}, {to: "fixing", via: "start_fix", fields: map[string]any{"assignee": person("alex")}}, {to: "fixed", via: "resolve"}}},
	}
}

// Two-week sprints: the last one, the active one, and the next.
var mobileSprints = []demoWorkItem{
	box("sprint", "starts_on", "ends_on", -24, -11, map[string]any{"goal": "Checkout without leaving the app"}),
	box("sprint", "starts_on", "ends_on", -10, 3, map[string]any{"goal": "Sign in and order history work offline"}),
	box("sprint", "starts_on", "ends_on", 4, 17, map[string]any{"goal": "Customers hear about their orders"}),
}

// mobileStart moves the sprints to where their dates put them.
func mobileStart(d *demo) error {
	return d.runJobs()
}

func mobileDemo() []demoWorkItem {
	approve := func(s ...string) []demoMove { return append(to(s...), demoMove{to: "done", via: "approve"}) }
	sprint := func(n int, f map[string]any) map[string]any {
		f["sprint"] = workItemRef(fmt.Sprintf("Sprint %d", n))
		return f
	}
	return []demoWorkItem{
		{typ: "story", title: "Sign In with Face ID", tags: []string{"auth", "ios"}, by: "priya", age: 9, fields: sprint(2, map[string]any{"points": 5}),
			path: to("doing"),
			children: []demoWorkItem{
				{typ: "task", title: "Keychain Storage for Tokens", by: "priya", age: 8, path: approve("doing", "review")},
				{typ: "task", title: "Biometric Prompt Copy", by: "jordan", age: 8, path: to("doing")},
				{typ: "task", title: "Fallback to Passcode", by: "priya", age: 7},
			}},
		{typ: "story", title: "Offline Mode for Order History", tags: []string{"offline"}, by: "alex", age: 11, fields: sprint(2, map[string]any{"points": 8}),
			path: to("doing", "review"),
			children: []demoWorkItem{
				{typ: "task", title: "Cache Orders in SQLite", by: "alex", age: 10, path: approve("doing", "review")},
				{typ: "task", title: "Sync When Back Online", by: "alex", age: 9, path: approve("doing", "review")},
			}},
		{typ: "story", title: "Push Notifications for Shipping Updates", tags: []string{"notifications"}, by: "jordan", age: 6, fields: sprint(3, map[string]any{"points": 5})},
		{typ: "story", title: "Dark Mode", tags: []string{"design"}, by: "priya", age: 21, fields: sprint(1, map[string]any{"points": 3}), path: approve("doing", "review")},
		{typ: "story", title: "Reorder from Order History", by: "alex", age: 4, fields: map[string]any{"points": 3}},
		{typ: "bug", title: "Android Back Button Closes Checkout", tags: []string{"android"}, by: "jordan", age: 3, fields: sprint(2, map[string]any{"points": 2}), path: to("doing")},
		{typ: "bug", title: "Crash When Rotating on Product Page", tags: []string{"ios"}, by: "priya", age: 2, fields: map[string]any{"points": 3}},
		{typ: "bug", title: "Badge Count Stays After Reading", by: "alex", age: 16, fields: sprint(2, map[string]any{"points": 1}),
			path: []demoMove{{to: "doing"}, {to: "review"}, {to: "doing", via: "send_back", comment: "Still shows 1 after a cold start."}}},
	}
}

// A six-week cycle and its cool-down. The cycle is set up ahead, for the
// betting table; crmStart then moves it two weeks into the past.
var crmCycles = []demoWorkItem{
	box("cycle", "starts_on", "ends_on", 1, 42, nil),
	box("cooldown", "starts_on", "ends_on", 43, 56, nil),
}

// crmStart starts the cycle the shared inbox was bet on, as if two weeks
// ago: the bet moves to building, and the team finds its scopes and work items.
func crmStart(d *demo) error {
	for title, days := range map[string][2]int{"Cool-Down 1": {28, 41}, "Cycle 1": {-14, 27}} {
		item, err := model.Query[models.WorkItem]().WhereEq("project_id", d.project.ID).WhereEq("title", title).First(d.ctx)
		if err != nil {
			return err
		}
		fields := map[string]any{"starts_on": day(d.ctx, days[0]), "ends_on": day(d.ctx, days[1])}
		if err := actions.UpdateWorkItem(d.ctx, d.project, d.people["priya"], &item, actions.WorkItemEdit{Fields: fields}); err != nil {
			return fmt.Errorf("moving %s: %w", title, err)
		}
	}
	if err := d.runJobs(); err != nil {
		return err
	}
	pitch, err := model.Query[models.WorkItem]().WhereEq("project_id", d.project.ID).WhereEq("title", "Shared Inbox for Sales Emails").First(d.ctx)
	if err != nil {
		return err
	}
	return d.seed(crmScopes(), &pitch)
}

func crmScopes() []demoWorkItem {
	return []demoWorkItem{
		{typ: "scope", title: "Threading by Contact", by: "priya", age: 10, fields: map[string]any{"position": 70, "assignee": person("priya")}, path: to("downhill")},
		{typ: "scope", title: "Assign a Thread", by: "alex", age: 9, fields: map[string]any{"position": 35, "assignee": person("alex")},
			children: []demoWorkItem{
				{typ: "task", title: "Assignee Picker", by: "alex", age: 8, path: to("done")},
				{typ: "task", title: "Notify the New Assignee", by: "alex", age: 7},
			}},
		{typ: "scope", title: "Reply from Team Address", by: "jordan", age: 8, fields: map[string]any{"position": 10}},
	}
}

func crmDemo() []demoWorkItem {
	return []demoWorkItem{
		{typ: "pitch", title: "Shared Inbox for Sales Emails", by: "priya", age: 14,
			fields: map[string]any{
				"appetite":     "big",
				"problem":      "Reps forward customer emails to each other and replies get lost between three inboxes.",
				"solution":     "One inbox per account, threaded by contact, with assignment and a reply-from-team address.",
				"rabbit_holes": []string{"Full IMAP sync", "Rich text editor"},
				"no_gos":       []string{"No mobile app this cycle", "No email templates"},
				"assignee":     person("priya"),
			},
			path: append(to("shaping", "pitched"), demoMove{to: "bet", fields: map[string]any{"cycle": workItemRef("Cycle 1")}})},
		{typ: "pitch", title: "Deal Stage Forecast", by: "alex", age: 6,
			fields: map[string]any{"appetite": "small", "problem": "Managers rebuild the quarterly forecast in a spreadsheet every Monday."},
			path:   to("shaping")},
		{typ: "pitch", title: "Import Contacts from CSV", by: "jordan", age: 3},
		{typ: "pitch", title: "Calendar Sync", by: "priya", age: 30, fields: map[string]any{"appetite": "big"}, path: to("shaping", "let_go")},
		{typ: "chore", title: "Upgrade the Postgres Driver", by: "jordan", age: 5, fields: map[string]any{"assignee": person("jordan")}},
		{typ: "chore", title: "Fix Flaky Export Test", by: "alex", age: 2},
	}
}

// Four-week releases: the shipped one, the open one, and the next.
var libReleases = []demoWorkItem{
	box("release", "starts_on", "ships_on", -40, -13, map[string]any{"theme": "Retries and timeouts"}),
	box("release", "starts_on", "ships_on", -12, 15, map[string]any{"theme": "Streaming responses"}),
	box("release", "starts_on", "ships_on", 16, 43, nil),
}

// libStart ships 2.1 and opens 2.2, as their dates have.
func libStart(d *demo) error {
	return d.runJobs()
}

func libDemo() []demoWorkItem {
	merge := func(s ...string) []demoMove { return append(to(s...), demoMove{to: "merged", via: "merge"}) }
	in := func(n int, f map[string]any) map[string]any {
		f["release"] = workItemRef(fmt.Sprintf("2.%d", n))
		return f
	}
	return []demoWorkItem{
		{typ: "feature", title: "Retry Idempotent Requests", by: "priya", age: 38, fields: in(1, map[string]any{"priority": "normal", "assignee": person("priya")}), path: merge("doing", "review")},
		{typ: "feature", title: "Per-Request Timeouts", by: "alex", age: 36, fields: in(1, map[string]any{"priority": "normal", "assignee": person("alex")}), path: merge("doing", "review")},
		{typ: "bug", title: "Connection Pool Leaks on Cancel", by: "jordan", age: 30, fields: in(1, map[string]any{"priority": "critical", "assignee": person("jordan")}), path: merge("doing", "review")},
		{typ: "chore", title: "Drop Support for Node 18", by: "alex", age: 25, fields: in(1, map[string]any{"priority": "low"}), path: merge("doing", "review")},

		{typ: "feature", title: "Stream Response Bodies", by: "priya", age: 11, fields: in(2, map[string]any{"priority": "normal", "assignee": person("priya")}), path: to("doing", "review")},
		{typ: "feature", title: "Server-Sent Events Helper", by: "alex", age: 10, fields: in(2, map[string]any{"priority": "normal", "assignee": person("alex")}), path: to("doing")},
		{typ: "feature", title: "Backpressure for Large Downloads", by: "jordan", age: 9, fields: in(2, map[string]any{"priority": "low"})},
		{typ: "bug", title: "Headers Lost on Redirect", by: "jordan", age: 8, fields: in(2, map[string]any{"priority": "critical", "assignee": person("jordan")}), path: merge("doing", "review")},
		{typ: "chore", title: "Document Streaming in the Guide", by: "priya", age: 5, fields: in(2, map[string]any{"priority": "normal"})},

		{typ: "feature", title: "HTTP/3 Transport", by: "alex", age: 6, fields: in(3, map[string]any{"priority": "normal"})},
		{typ: "feature", title: "Request Hooks for Tracing", by: "priya", age: 4, fields: in(3, map[string]any{"priority": "low"})},

		{typ: "feature", title: "Built-In Response Cache", by: "jordan", age: 3, fields: map[string]any{"priority": "low"}},
		{typ: "bug", title: "Proxy Settings Ignored on Windows", by: "alex", age: 2, fields: map[string]any{"priority": "normal"}},
		{typ: "feature", title: "XML Response Parsing", by: "priya", age: 20, fields: map[string]any{"priority": "low"},
			path: []demoMove{{to: "dropped", fields: map[string]any{"reason": "Out of scope: users parse XML with the library of their choice."}}}},
	}
}

func webDemo(ctx context.Context) []demoWorkItem {
	at := func(m string, f map[string]any) map[string]any {
		f["milestone"] = workItemRef(m)
		return f
	}
	return []demoWorkItem{
		{typ: "milestone", title: "Content Freeze", by: "priya", age: 30, fields: map[string]any{"due": day(ctx, -3)}, path: []demoMove{{to: "reached", via: "reach"}}},
		{typ: "milestone", title: "Beta for Partners", by: "priya", age: 30, fields: map[string]any{"due": day(ctx, 12)}},
		{typ: "milestone", title: "Public Launch", by: "priya", age: 30, fields: map[string]any{"due": day(ctx, 33)}},

		{typ: "page", title: "Write the Pricing Copy", by: "alex", age: 25, fields: at("Content Freeze", map[string]any{"assignee": person("alex")}), path: to("doing", "done")},
		{typ: "page", title: "Home Page", by: "jordan", age: 20, fields: at("Beta for Partners", map[string]any{"assignee": person("jordan")}), path: to("doing")},
		{typ: "page", title: "Pricing Page", by: "alex", age: 18, fields: at("Beta for Partners", map[string]any{"assignee": person("alex")}), path: to("doing", "done")},
		{typ: "page", title: "Docs Landing", by: "priya", age: 15, fields: at("Beta for Partners", map[string]any{})},
		{typ: "task", title: "Partner Sign-In", by: "jordan", age: 12, fields: at("Beta for Partners", map[string]any{"assignee": person("jordan")})},
		{typ: "page", title: "Customer Stories", by: "alex", age: 10, fields: at("Public Launch", map[string]any{})},
		{typ: "task", title: "Redirects from the Old Site", by: "priya", age: 8, fields: at("Public Launch", map[string]any{"assignee": person("priya")})},
		{typ: "task", title: "Launch Announcement", by: "priya", age: 4, fields: at("Public Launch", map[string]any{})},
		{typ: "page", title: "Careers Page", by: "jordan", age: 2},
	}
}
