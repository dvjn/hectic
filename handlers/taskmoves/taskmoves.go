// Package taskmoves moves tasks between statuses through their workflow.
package taskmoves

import (
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/scope"
	"app/models"
)

type Move struct {
	To          string         `json:"to"`
	Via         string         `json:"via"`
	Comment     string         `json:"comment"`
	Description *string        `json:"description"`
	Tags        *[]string      `json:"tags"`
	Fields      map[string]any `json:"fields"`
}

func Store(r *web.Request) *web.Response {
	s, err := scope.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	number, err := strconv.Atoi(r.PathValue("task"))
	if err != nil {
		return web.Fail(err)
	}
	task, err := model.Query[models.Task]().WhereEq("project_id", s.Project.ID).WhereEq("number", number).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[Move]()
	if err != nil {
		return web.Fail(err)
	}

	err = actions.TransitionTask(r, s.Project, models.CurrentUser(r), &task, actions.Move{
		To: in.To, Via: in.Via, Comment: in.Comment, Description: in.Description, Tags: in.Tags, Fields: in.Fields,
	})
	if err != nil {
		return scope.Fail(err)
	}
	return web.Back()
}
