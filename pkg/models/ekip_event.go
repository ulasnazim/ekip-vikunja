// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package models

import (
	"encoding/json"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"github.com/ThreeDotsLabs/watermill/message"
	"xorm.io/xorm"
)

// Ekip: a small log of the task events the team chats are told about (new task, completion, assignment,
// comment), with who did it. Vikunja itself does not keep this; a notifier reads it through GET /ekip-events.

const (
	EkipEventTaskCreated  = "task.created"
	EkipEventTaskUpdated  = "task.updated"
	EkipEventTaskAssigned = "task.assigned"
	EkipEventTaskComment  = "task.comment"

	ekipEventKeepDays = 30
	ekipEventPageSize = 500
)

type EkipEvent struct {
	ID         int64     `xorm:"bigint autoincr not null unique pk" json:"id"`
	Kind       string    `xorm:"varchar(32) not null" json:"kind"`
	TaskID     int64     `xorm:"bigint not null index" json:"task_id"`
	ProjectID  int64     `xorm:"bigint not null index" json:"project_id"`
	DoerID     int64     `xorm:"bigint not null default 0" json:"-"`
	AssigneeID int64     `xorm:"bigint not null default 0" json:"-"`
	CommentID  int64     `xorm:"bigint not null default 0" json:"-"`
	Done       bool      `xorm:"not null default false" json:"done"`
	Created    time.Time `xorm:"created not null" json:"created"`
}

func (EkipEvent) TableName() string { return "ekip_events" }

// EkipRecordEvent is the listener that writes one event kind to the log.
type EkipRecordEvent struct {
	Kind string
}

func (l *EkipRecordEvent) Name() string { return "ekip.record." + l.Kind }

type ekipEventPayload struct {
	Task *struct {
		ID        int64 `json:"id"`
		ProjectID int64 `json:"project_id"`
		Done      bool  `json:"done"`
	} `json:"task"`
	Doer *struct {
		ID int64 `json:"id"`
	} `json:"doer"`
	Assignee *struct {
		ID int64 `json:"id"`
	} `json:"assignee"`
	Comment *struct {
		ID int64 `json:"id"`
	} `json:"comment"`
}

func (l *EkipRecordEvent) Handle(msg *message.Message) error {
	var p ekipEventPayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil {
		return err
	}
	if p.Task == nil || p.Task.ID == 0 {
		return nil
	}
	e := &EkipEvent{Kind: l.Kind, TaskID: p.Task.ID, ProjectID: p.Task.ProjectID, Done: p.Task.Done}
	if p.Doer != nil {
		e.DoerID = p.Doer.ID
	}
	if p.Assignee != nil {
		e.AssigneeID = p.Assignee.ID
	}
	if p.Comment != nil {
		e.CommentID = p.Comment.ID
	}
	s := db.NewSession()
	defer s.Close()
	if e.ProjectID == 0 {
		if task, err := GetTaskByIDSimple(s, e.TaskID); err == nil {
			e.ProjectID = task.ProjectID
		}
	}
	if _, err := s.Insert(e); err != nil {
		_ = s.Rollback()
		return err
	}
	// Old entries are only needed until the notifier has read them.
	if e.ID%100 == 0 {
		if _, err := s.Where("created < ?", time.Now().AddDate(0, 0, -ekipEventKeepDays)).Delete(&EkipEvent{}); err != nil {
			_ = s.Rollback()
			return err
		}
	}
	return s.Commit()
}

// EkipEventView is an event with the names a chat message needs.
type EkipEventView struct {
	EkipEvent
	TaskTitle     string     `json:"task_title"`
	TaskDueDate   *time.Time `json:"task_due_date"`
	TaskPriority  int64      `json:"task_priority"`
	ProjectTitle  string     `json:"project_title"`
	RootProjectID int64      `json:"root_project_id"`
	RootTitle     string     `json:"root_project_title"`
	Doer          string     `json:"doer"`
	Assignee      string     `json:"assignee,omitempty"`
	Assignees     []string   `json:"assignees"`
	Comment       string     `json:"comment,omitempty"`
}

func ekipUserName(u *user.User) string {
	if u == nil {
		return ""
	}
	if u.Name != "" {
		return u.Name
	}
	return u.Username
}

func ekipShorten(text string, max int) string {
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max]) + "…"
}

// EkipEventsAfter returns the logged events after `after` in projects the caller can read, oldest first.
func EkipEventsAfter(s *xorm.Session, a web.Auth, after int64) ([]*EkipEventView, error) {
	events := []*EkipEvent{}
	if err := s.Where("id > ?", after).OrderBy("id asc").Limit(ekipEventPageSize).Find(&events); err != nil {
		return nil, err
	}
	readable := map[int64]bool{}
	users := map[int64]*user.User{}
	nameOf := func(id int64) string {
		if id == 0 {
			return ""
		}
		if _, ok := users[id]; !ok {
			u, err := user.GetUserByID(s, id)
			if err != nil {
				u = nil
			}
			users[id] = u
		}
		return ekipUserName(users[id])
	}
	result := []*EkipEventView{}
	for _, e := range events {
		task, err := GetTaskByIDSimple(s, e.TaskID)
		if err != nil {
			continue // deleted since
		}
		if _, seen := readable[task.ProjectID]; !seen {
			can, _, err := (&Project{ID: task.ProjectID}).CanRead(s, a)
			readable[task.ProjectID] = err == nil && can
		}
		if !readable[task.ProjectID] {
			continue
		}
		project, err := GetProjectSimpleByID(s, task.ProjectID)
		if err != nil {
			continue
		}
		root := project
		for root.ParentProjectID != nil && *root.ParentProjectID != 0 {
			parent, err := GetProjectSimpleByID(s, *root.ParentProjectID)
			if err != nil {
				break
			}
			root = parent
		}
		view := &EkipEventView{
			EkipEvent:     *e,
			TaskTitle:     task.Title,
			TaskPriority:  task.Priority,
			ProjectTitle:  project.Title,
			RootProjectID: root.ID,
			RootTitle:     root.Title,
			Doer:          nameOf(e.DoerID),
			Assignee:      nameOf(e.AssigneeID),
			Assignees:     []string{},
		}
		view.ProjectID = task.ProjectID
		if !task.DueDate.IsZero() {
			due := task.DueDate
			view.TaskDueDate = &due
		}
		assignees := []*TaskAssginee{}
		if err := s.Where("task_id = ?", task.ID).Find(&assignees); err == nil {
			for _, ta := range assignees {
				view.Assignees = append(view.Assignees, nameOf(ta.UserID))
			}
		}
		if e.CommentID != 0 {
			comment := &TaskComment{}
			if has, err := s.ID(e.CommentID).Get(comment); err == nil && has {
				view.Comment = ekipShorten(comment.Comment, 300)
			}
		}
		result = append(result, view)
	}
	return result, nil
}
