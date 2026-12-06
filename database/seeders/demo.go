package seeders

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/actions"
	"app/models"
)

// demoTask is a task the demo seeds: created by `by`, walked through
// `path` (statuses, with the values each move needs), and dated `age` days
// back so days in status and history read like a real project.
type demoTask struct {
	typ      string
	title    string
	desc     string
	tags     []string
	fields   map[string]any
	path     []demoMove
	age      int
	by       string
	children []demoTask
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

func (d *demo) seed(tasks []demoTask, parent *models.Task) error {
	for _, t := range tasks {
		if err := d.one(t, parent); err != nil {
			return fmt.Errorf("%s %q: %w", d.project.Key, t.title, err)
		}
	}
	return nil
}

func (d *demo) one(t demoTask, parent *models.Task) error {
	in := actions.NewTask{Type: t.typ, Title: t.title, Description: t.desc, Tags: t.tags, Fields: d.ids(t.fields)}
	if parent != nil {
		in.ParentID = &parent.ID
	}
	actor := d.people[t.by]
	task, err := actions.CreateTask(d.ctx, d.project, actor, in)
	if err != nil {
		return err
	}
	for _, m := range t.path {
		err := actions.TransitionTask(d.ctx, d.project, actor, task, actions.Move{To: m.to, Via: m.via, Comment: m.comment, Fields: d.ids(m.fields)})
		if err != nil {
			return fmt.Errorf("→ %s: %w", m.to, err)
		}
	}
	if err := d.age(task, t.age); err != nil {
		return err
	}
	return d.seed(t.children, task)
}

// ids turns the people named in field values into their ids.
func (d *demo) ids(fields map[string]any) map[string]any {
	out := map[string]any{}
	for name, v := range fields {
		if handle, ok := v.(person); ok {
			v = d.people[string(handle)].ID
		}
		out[name] = v
	}
	return out
}

// age moves a task's dates and history back, keeping their order: created
// `days` ago, its last move a third of the way since.
func (d *demo) age(task *models.Task, days int) error {
	if days == 0 {
		return nil
	}
	now := date.Now(d.ctx)
	created := now.Add(-time.Duration(days) * 24 * time.Hour)
	moved := now.Add(-time.Duration(days) * 16 * time.Hour)
	if _, err := db.Table("tasks").WhereEq("id", task.ID).Update(d.ctx, db.Values{
		"created_at": created, "updated_at": moved, "status_changed_at": moved,
	}); err != nil {
		return err
	}
	if _, err := db.Table("task_changes").WhereEq("task_id", task.ID).WhereEq("kind", "create").Update(d.ctx, db.Values{"created_at": created}); err != nil {
		return err
	}
	_, err := db.Table("task_changes").WhereEq("task_id", task.ID).WhereNe("kind", "create").Update(d.ctx, db.Values{"created_at": moved})
	return err
}

// person names a seeded user by handle in a user field.
type person string

func day(ctx context.Context, offset int) string {
	return date.Today(ctx).AddDays(offset).String()
}

func shopDemo(ctx context.Context) []demoTask {
	return []demoTask{
		{typ: "story", title: "Save Multiple Shipping Addresses", tags: []string{"checkout", "accounts"}, by: "alex", age: 12,
			desc:   "Customers who ship to home and office re-enter an address every time. Let them keep several and pick one at checkout.",
			fields: map[string]any{"estimate": 5, "assignee": person("alex"), "area": "web", "due": day(ctx, 6)},
			path:   to("doing"),
			children: []demoTask{
				{typ: "task", title: "Address Book Table and Model", by: "alex", age: 11, fields: map[string]any{"estimate": 2, "assignee": person("alex")}, path: to("doing", "review")},
				{typ: "task", title: "Address Picker at Checkout", by: "alex", age: 9, fields: map[string]any{"estimate": 3, "assignee": person("alex")}, path: to("doing")},
				{typ: "task", title: "Default Address in Account Settings", by: "alex", age: 9, fields: map[string]any{"estimate": 1}},
			}},
		{typ: "story", title: "Remember Last Used Payment Method", tags: []string{"payments"}, by: "priya", age: 10,
			fields: map[string]any{"estimate": 3, "assignee": person("priya"), "area": "api", "due": day(ctx, 2)},
			path:   to("doing", "review"),
			children: []demoTask{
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
		{typ: "story", title: "Wishlist Sharing", tags: []string{"accounts"}, by: "alex", age: 25,
			fields: map[string]any{"estimate": 3, "assignee": person("alex"), "area": "web"},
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

func mobileDemo() []demoTask {
	approve := func(s ...string) []demoMove { return append(to(s...), demoMove{to: "done", via: "approve"}) }
	return []demoTask{
		{typ: "story", title: "Sign In with Face ID", tags: []string{"auth", "ios"}, by: "priya", age: 9, fields: map[string]any{"points": 5},
			path: to("doing"),
			children: []demoTask{
				{typ: "task", title: "Keychain Storage for Tokens", by: "priya", age: 8, path: approve("doing", "review")},
				{typ: "task", title: "Biometric Prompt Copy", by: "jordan", age: 8, path: to("doing")},
				{typ: "task", title: "Fallback to Passcode", by: "priya", age: 7},
			}},
		{typ: "story", title: "Offline Mode for Order History", tags: []string{"offline"}, by: "alex", age: 11, fields: map[string]any{"points": 8},
			path: to("doing", "review"),
			children: []demoTask{
				{typ: "task", title: "Cache Orders in SQLite", by: "alex", age: 10, path: approve("doing", "review")},
				{typ: "task", title: "Sync When Back Online", by: "alex", age: 9, path: approve("doing", "review")},
			}},
		{typ: "story", title: "Push Notifications for Shipping Updates", tags: []string{"notifications"}, by: "jordan", age: 6, fields: map[string]any{"points": 5}},
		{typ: "story", title: "Dark Mode", tags: []string{"design"}, by: "priya", age: 21, fields: map[string]any{"points": 3}, path: approve("doing", "review")},
		{typ: "story", title: "Reorder from Order History", by: "alex", age: 4, fields: map[string]any{"points": 3}},
		{typ: "bug", title: "Android Back Button Closes Checkout", tags: []string{"android"}, by: "jordan", age: 3, fields: map[string]any{"points": 2}, path: to("doing")},
		{typ: "bug", title: "Crash When Rotating on Product Page", tags: []string{"ios"}, by: "priya", age: 2, fields: map[string]any{"points": 3}},
		{typ: "bug", title: "Badge Count Stays After Reading", by: "alex", age: 16, fields: map[string]any{"points": 1},
			path: []demoMove{{to: "doing"}, {to: "review"}, {to: "doing", via: "send_back", comment: "Still shows 1 after a cold start."}}},
	}
}

func crmDemo() []demoTask {
	return []demoTask{
		{typ: "pitch", title: "Shared Inbox for Sales Emails", by: "priya", age: 14,
			fields: map[string]any{
				"appetite":     "big",
				"problem":      "Reps forward customer emails to each other and replies get lost between three inboxes.",
				"solution":     "One inbox per account, threaded by contact, with assignment and a reply-from-team address.",
				"rabbit_holes": []string{"Full IMAP sync", "Rich text editor"},
				"no_gos":       []string{"No mobile app this cycle", "No email templates"},
				"assignee":     person("priya"),
			},
			path: to("shaping", "pitched"),
			children: []demoTask{
				{typ: "scope", title: "Threading by Contact", by: "priya", age: 10, fields: map[string]any{"position": 70, "assignee": person("priya")}, path: to("downhill")},
				{typ: "scope", title: "Assign a Thread", by: "alex", age: 9, fields: map[string]any{"position": 35, "assignee": person("alex")},
					children: []demoTask{
						{typ: "task", title: "Assignee Picker", by: "alex", age: 8, path: to("done")},
						{typ: "task", title: "Notify the New Assignee", by: "alex", age: 7},
					}},
				{typ: "scope", title: "Reply from Team Address", by: "jordan", age: 8, fields: map[string]any{"position": 10}},
			}},
		{typ: "pitch", title: "Deal Stage Forecast", by: "alex", age: 6,
			fields: map[string]any{"appetite": "small", "problem": "Managers rebuild the quarterly forecast in a spreadsheet every Monday."},
			path:   to("shaping")},
		{typ: "pitch", title: "Import Contacts from CSV", by: "jordan", age: 3},
		{typ: "pitch", title: "Calendar Sync", by: "priya", age: 30, fields: map[string]any{"appetite": "big"}, path: to("shaping", "let_go")},
		{typ: "chore", title: "Upgrade the Postgres Driver", by: "jordan", age: 5, fields: map[string]any{"assignee": person("jordan")}},
		{typ: "chore", title: "Fix Flaky Export Test", by: "alex", age: 2},
	}
}
