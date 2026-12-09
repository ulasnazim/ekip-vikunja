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

// Ekip: tables for shared sheets (see pkg/models/ekip_sheet.go).

type ekipSheet20261210090000 struct {
	ID          int64     `xorm:"bigint autoincr not null unique pk"`
	ProjectID   int64     `xorm:"bigint not null index"`
	Title       string    `xorm:"varchar(250) not null"`
	Rows        int       `xorm:"not null default 50"`
	Cols        int       `xorm:"not null default 12"`
	Meta        string    `xorm:"text"`
	Revision    int64     `xorm:"bigint not null default 0"`
	CreatedByID int64     `xorm:"bigint not null"`
	Created     time.Time `xorm:"created not null"`
	Updated     time.Time `xorm:"updated not null"`
}

func (ekipSheet20261210090000) TableName() string { return "ekip_sheets" }

type ekipSheetCell20261210090000 struct {
	ID          int64     `xorm:"bigint autoincr not null unique pk"`
	SheetID     int64     `xorm:"bigint not null unique(cell) index"`
	Row         int       `xorm:"'row_index' not null unique(cell)"`
	Col         int       `xorm:"'col_index' not null unique(cell)"`
	Value       string    `xorm:"text"`
	Revision    int64     `xorm:"bigint not null index"`
	UpdatedByID int64     `xorm:"bigint not null"`
	Updated     time.Time `xorm:"updated not null"`
}

func (ekipSheetCell20261210090000) TableName() string { return "ekip_sheet_cells" }

type ekipSheetChange20261210090000 struct {
	ID       int64     `xorm:"bigint autoincr not null unique pk"`
	SheetID  int64     `xorm:"bigint not null index"`
	Row      int       `xorm:"'row_index' not null"`
	Col      int       `xorm:"'col_index' not null"`
	OldValue string    `xorm:"text"`
	NewValue string    `xorm:"text"`
	UserID   int64     `xorm:"bigint not null"`
	Revision int64     `xorm:"bigint not null"`
	Created  time.Time `xorm:"created not null"`
}

func (ekipSheetChange20261210090000) TableName() string { return "ekip_sheet_changes" }

func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID:          "20261210090000",
		Description: "Ekip: add shared sheet tables",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync(ekipSheet20261210090000{}, ekipSheetCell20261210090000{}, ekipSheetChange20261210090000{}) //nolint:forbidigo // brand-new tables, nothing to drop
		},
		Rollback: func(tx *xorm.Engine) error {
			return tx.DropTables(ekipSheetChange20261210090000{}, ekipSheetCell20261210090000{}, ekipSheet20261210090000{})
		},
	})
}
