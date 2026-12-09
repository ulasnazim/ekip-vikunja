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
	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

// Ekip: per-cell formatting for shared sheets.

type ekipSheetCell20261210100000 struct {
	Style string `xorm:"varchar(120) not null default ''"`
}

func (ekipSheetCell20261210100000) TableName() string { return "ekip_sheet_cells" }

func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID:          "20261210100000",
		Description: "Ekip: add formatting to shared sheet cells",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync(ekipSheetCell20261210100000{}) //nolint:forbidigo // only adds the new column
		},
		Rollback: func(tx *xorm.Engine) error {
			return dropTableColum(tx, "ekip_sheet_cells", "style")
		},
	})
}
