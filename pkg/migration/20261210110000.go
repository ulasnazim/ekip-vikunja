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

package migration

import (
	"time"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

// Ekip: the log of task events read by the team chat notifier (see pkg/models/ekip_event.go).

type ekipEvent20261210110000 struct {
	ID         int64     `xorm:"bigint autoincr not null unique pk"`
	Kind       string    `xorm:"varchar(32) not null"`
	TaskID     int64     `xorm:"bigint not null index"`
	ProjectID  int64     `xorm:"bigint not null index"`
	DoerID     int64     `xorm:"bigint not null default 0"`
	AssigneeID int64     `xorm:"bigint not null default 0"`
	CommentID  int64     `xorm:"bigint not null default 0"`
	Done       bool      `xorm:"not null default false"`
	Created    time.Time `xorm:"created not null"`
}

func (ekipEvent20261210110000) TableName() string { return "ekip_events" }

func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID:          "20261210110000",
		Description: "Ekip: add the task event log for team chat notifications",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync(ekipEvent20261210110000{}) //nolint:forbidigo // brand-new table
		},
		Rollback: func(tx *xorm.Engine) error {
			return tx.DropTables(ekipEvent20261210110000{})
		},
	})
}
