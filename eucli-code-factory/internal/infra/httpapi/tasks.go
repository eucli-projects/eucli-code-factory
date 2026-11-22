package httpapi

import (
	"context"
	"fmt"

	"eucli-code-factory/internal/api"
	space "eucli-code-factory/internal/space/domain"
	task "eucli-code-factory/internal/task/domain"
)

func (s *Server) ListTasks(_ context.Context, req api.ListTasksRequestObject) (api.ListTasksResponseObject, error) {
	if s.tasks == nil {
		return nil, fmt.Errorf("服务器未启用任务管理模块")
	}
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	var status string
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	list, err := s.tasks.List(id, status)
	if err != nil {
		return nil, err
	}
	out := make([]api.Task, 0, len(list))
	for _, item := range list {
		out = append(out, taskResponse(item))
	}
	return api.ListTasks200JSONResponse{Tasks: out}, nil
}

func (s *Server) CreateTask(_ context.Context, req api.CreateTaskRequestObject) (api.CreateTaskResponseObject, error) {
	if s.tasks == nil {
		return nil, fmt.Errorf("服务器未启用任务管理模块")
	}
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	created, err := s.tasks.NewTask(id, req.Body.Name)
	if err != nil {
		return nil, err
	}
	return api.CreateTask201JSONResponse(taskResponse(created)), nil
}

func (s *Server) ArchiveTask(_ context.Context, req api.ArchiveTaskRequestObject) (api.ArchiveTaskResponseObject, error) {
	if s.tasks == nil {
		return nil, fmt.Errorf("服务器未启用任务管理模块")
	}
	id, err := space.ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	archived, err := s.tasks.Archive(id, req.Body.Task)
	if err != nil {
		return nil, err
	}
	return api.ArchiveTask200JSONResponse(taskResponse(archived)), nil
}

func taskResponse(t task.Info) api.Task {
	out := api.Task{
		Name:   t.Name,
		Number: t.Number,
		Status: api.TaskStatus(t.Status),
		Path:   t.Path,
	}
	if len(t.ActiveBranches) > 0 {
		branches := make([]string, len(t.ActiveBranches))
		copy(branches, t.ActiveBranches)
		out.ActiveBranches = &branches
	}
	return out
}
