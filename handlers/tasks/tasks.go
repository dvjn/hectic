package tasks

import (
	"context"

	"maps"
	"slices"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

type NewTask struct {
	Type        string         `json:"type"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Tags        []string       `json:"tags"`
	ParentID    *int64         `json:"parent_id"`
	Fields      map[string]any `json:"fields"`
}

func Store(r *web.Request) *web.Response {
	s, err := scope.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[NewTask]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = actions.CreateTask(r, s.Project, models.CurrentUser(r), actions.NewTask{
		Type: in.Type, Title: in.Title, Description: in.Description, Tags: in.Tags, ParentID: in.ParentID, Fields: in.Fields,
	})
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}

func Show(r *web.Request) *web.Response {
	s, task, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	rows, err := scope.Tasks(r, s.Project, s.Config.Project, []models.Task{*task})
	if err != nil {
		return web.Fail(err)
	}
	computed, err := actions.ComputedFields(r, s.Project, task, user)
	if err != nil {
		return web.Fail(err)
	}
	values := map[string]any{}
	for name, c := range computed {
		v := map[string]any{"value": c.Value}
		if c.Err != nil {
			v["error"] = c.Err.Error()
		}
		values[name] = v
	}
	history, err := history(r, task)
	if err != nil {
		return web.Fail(err)
	}
	others, err := model.Query[models.Task]().WhereEq("project_id", s.Project.ID).WhereNe("id", task.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	candidates := make([]map[string]any, len(others))
	used := map[string]bool{}
	for i, t := range others {
		candidates[i] = map[string]any{"id": t.ID, "key": t.Key(s.Project), "title": t.Title, "type": t.Type}
		for _, tag := range t.Tags.V {
			used[tag] = true
		}
	}
	members, err := scope.Members(r, s.Workspace)
	if err != nil {
		return web.Fail(err)
	}

	props, err := scope.Shell(r, s.Workspace, s)
	if err != nil {
		return web.Fail(err)
	}
	props["schema"] = scope.Schema(s.Config.Project)
	props["task"] = rows[0]
	props["computed"] = values
	props["history"] = history
	props["candidates"] = candidates
	props["members"] = members
	props["tags"] = slices.Sorted(maps.Keys(used))
	return inertia.Render("Tasks/Show", props)
}

type TaskEdit struct {
	Title        *string        `json:"title"`
	Description  *string        `json:"description"`
	Tags         *[]string      `json:"tags"`
	ParentID     *int64         `json:"parent_id"`
	RemoveParent bool           `json:"remove_parent"`
	Fields       map[string]any `json:"fields"`
	View         string         `json:"view"`
}

func Update(r *web.Request) *web.Response {
	s, task, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[TaskEdit]()
	if err != nil {
		return web.Fail(err)
	}

	var ctx context.Context = r
	if in.View != "" {
		ctx = actions.FromView(ctx, in.View)
	}
	err = actions.UpdateTask(ctx, s.Project, models.CurrentUser(r), task, actions.TaskEdit{
		Title: in.Title, Description: in.Description, Tags: in.Tags, ParentID: in.ParentID, RemoveParent: in.RemoveParent, Fields: in.Fields,
	})
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}

// Removal names the view to return to after a delete, the one the task was
// opened from.
type Removal struct {
	View string `json:"view"`
}

func Destroy(r *web.Request) *web.Response {
	s, task, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.DeleteTask(r, s.Project, models.CurrentUser(r), task); err != nil {
		return scope.Fail(err)
	}
	project := "/w/" + s.Workspace.Slug + "/" + s.Project.Key
	in, _ := r.Query[Removal]()
	for _, v := range scope.Views(s.Config.Project) {
		if v.Name == in.View {
			return web.Redirect(project + "/views/" + v.Name)
		}
	}
	return web.Redirect(project)
}

func find(r *web.Request) (*scope.Project, *models.Task, error) {
	s, err := scope.Find(r)
	if err != nil {
		return nil, nil, err
	}
	number, err := strconv.Atoi(r.PathValue("task"))
	if err != nil {
		return nil, nil, err
	}
	task, err := model.Query[models.Task]().WhereEq("project_id", s.Project.ID).WhereEq("number", number).First(r)
	if err != nil {
		return nil, nil, err
	}
	return s, &task, nil
}

func history(r *web.Request, task *models.Task) ([]map[string]any, error) {
	changes, err := model.Query[models.TaskChange]().WhereEq("task_id", task.ID).OrderByDesc("id").Get(r)
	if err != nil {
		return nil, err
	}
	var actorIDs []int64
	for _, c := range changes {
		if c.ActorID != nil {
			actorIDs = append(actorIDs, *c.ActorID)
		}
	}
	names := map[int64]string{}
	if len(actorIDs) > 0 {
		users, err := model.Query[models.User]().WhereIn("id", actorIDs).Get(r)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			names[u.ID] = u.Name
		}
	}
	out := make([]map[string]any, len(changes))
	for i, c := range changes {
		row := map[string]any{
			"id": c.ID, "kind": c.Kind, "from": c.FromStatus, "to": c.ToStatus, "transition": c.Transition,
			"diff": c.Diff.V, "comment": c.Comment, "createdAt": c.CreatedAt, "source": c.Source.V,
		}
		if c.Error != nil {
			row["failures"] = c.Error.V["after"]
		}
		if c.ActorID != nil {
			row["actor"] = names[*c.ActorID]
		}
		out[i] = row
	}
	return out, nil
}
