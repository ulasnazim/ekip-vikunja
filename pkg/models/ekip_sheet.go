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

// Ekip: shared sheets inside a project. A sheet is a free-form grid that everyone who can see the project can read,
// and everyone who can write to it can edit. Every edit is stored per cell, so two people editing different cells
// never overwrite each other, and every change is kept in a history with who made it and when.

package models

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

const (
	ekipSheetMaxTitle      = 120
	ekipSheetMaxValue      = 10000
	ekipSheetMaxRows       = 2000
	ekipSheetMaxCols       = 100
	ekipSheetMaxMeta       = 20000
	ekipSheetMaxBatch      = 1000
	ekipSheetDefaultRows   = 50
	ekipSheetDefaultCols   = 12
	ekipSheetHistoryLength = 300
)

// EkipSheet is one shared grid that belongs to a project.
type EkipSheet struct {
	ID          int64     `xorm:"bigint autoincr not null unique pk" json:"id"`
	ProjectID   int64     `xorm:"bigint not null index" json:"project_id"`
	Title       string    `xorm:"varchar(250) not null" json:"title"`
	Rows        int       `xorm:"not null default 50" json:"rows"`
	Cols        int       `xorm:"not null default 12" json:"cols"`
	Meta        string    `xorm:"text" json:"meta"`
	Revision    int64     `xorm:"bigint not null default 0" json:"revision"`
	CreatedByID int64     `xorm:"bigint not null" json:"-"`
	Created     time.Time `xorm:"created not null" json:"created"`
	Updated     time.Time `xorm:"updated not null" json:"updated"`
}

func (EkipSheet) TableName() string { return "ekip_sheets" }

// EkipSheetCell holds the current value of one cell. Revision tells clients which cells changed since they last looked.
type EkipSheetCell struct {
	ID          int64     `xorm:"bigint autoincr not null unique pk" json:"-"`
	SheetID     int64     `xorm:"bigint not null unique(cell) index" json:"-"`
	Row         int       `xorm:"'row_index' not null unique(cell)" json:"row"`
	Col         int       `xorm:"'col_index' not null unique(cell)" json:"col"`
	Value       string    `xorm:"text" json:"value"`
	Style       string    `xorm:"varchar(120) not null default ''" json:"style"`
	Revision    int64     `xorm:"bigint not null index" json:"revision"`
	UpdatedByID int64     `xorm:"bigint not null" json:"updated_by_id"`
	Updated     time.Time `xorm:"updated not null" json:"updated"`
}

func (EkipSheetCell) TableName() string { return "ekip_sheet_cells" }

// EkipSheetChange is one entry in a sheet's history.
type EkipSheetChange struct {
	ID       int64     `xorm:"bigint autoincr not null unique pk" json:"id"`
	SheetID  int64     `xorm:"bigint not null index" json:"-"`
	Row      int       `xorm:"'row_index' not null" json:"row"`
	Col      int       `xorm:"'col_index' not null" json:"col"`
	OldValue string    `xorm:"text" json:"old_value"`
	NewValue string    `xorm:"text" json:"new_value"`
	UserID   int64     `xorm:"bigint not null" json:"user_id"`
	Revision int64     `xorm:"bigint not null" json:"revision"`
	Created  time.Time `xorm:"created not null" json:"created"`
}

func (EkipSheetChange) TableName() string { return "ekip_sheet_changes" }

// EkipSheetCellEdit is one cell a client wants to set. An empty value clears the cell.
// EkipSheetStyleEdit sets the formatting of one cell; see ekipSheetValidStyle for the format.
type EkipSheetStyleEdit struct {
	Row   int    `json:"row"`
	Col   int    `json:"col"`
	Style string `json:"style"`
}

var ekipSheetStylePart = regexp.MustCompile(`^(b|i|u|s|a:[lcr]|c:#[0-9a-f]{6}|f:#[0-9a-f]{6})$`)

// ekipSheetValidStyle accepts formatting written as ";"-separated tokens: b, i, u, s (bold, italic, underline,
// strikethrough), a:l|c|r (alignment), c:#rrggbb (text colour) and f:#rrggbb (fill). Only these tokens are allowed,
// because the browser turns them into cell styling.
func ekipSheetValidStyle(style string) bool {
	if style == "" {
		return true
	}
	if len(style) > 120 {
		return false
	}
	for _, part := range strings.Split(style, ";") {
		if !ekipSheetStylePart.MatchString(part) {
			return false
		}
	}
	return true
}

type EkipSheetCellEdit struct {
	Row   int    `json:"row"`
	Col   int    `json:"col"`
	Value string `json:"value"`
}

// EkipSheetUser is the part of a user shown next to history entries.
type EkipSheetUser struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
}

var (
	ErrEkipSheetNotFound = errors.New("the sheet does not exist")
	ErrEkipSheetInvalid  = errors.New("the sheet request is not valid")
)

func ekipSheetCleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > ekipSheetMaxTitle {
		return "", ErrEkipSheetInvalid
	}
	return title, nil
}

func ekipSheetCheckMeta(meta string) error {
	if meta == "" {
		return nil
	}
	if len(meta) > ekipSheetMaxMeta {
		return ErrEkipSheetInvalid
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(meta), &obj); err != nil {
		return ErrEkipSheetInvalid
	}
	return nil
}

// ekipSheetProjectAccess loads a project's permissions for the caller. Link shares are refused: sheets are for people.
func ekipSheetProjectAccess(s *xorm.Session, a web.Auth, projectID int64) (canRead, canWrite bool, err error) {
	if _, err := user.GetFromAuth(a); err != nil {
		return false, false, err
	}
	p := &Project{ID: projectID}
	canRead, _, err = p.CanRead(s, a)
	if err != nil || !canRead {
		return false, false, err
	}
	canWrite, err = p.CanWrite(s, a)
	return canRead, canWrite, err
}

func ekipSheetGet(s *xorm.Session, sheetID int64) (*EkipSheet, error) {
	sheet := &EkipSheet{}
	has, err := s.Where("id = ?", sheetID).Get(sheet)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, ErrEkipSheetNotFound
	}
	return sheet, nil
}

// EkipSheetAccess loads a sheet and tells whether the caller may read and write it.
func EkipSheetAccess(s *xorm.Session, a web.Auth, sheetID int64) (sheet *EkipSheet, canRead, canWrite bool, err error) {
	sheet, err = ekipSheetGet(s, sheetID)
	if err != nil {
		return nil, false, false, err
	}
	canRead, canWrite, err = ekipSheetProjectAccess(s, a, sheet.ProjectID)
	return sheet, canRead, canWrite, err
}

// EkipSheetsForProject lists a project's sheets. The second value is false when the caller may not see the project.
func EkipSheetsForProject(s *xorm.Session, a web.Auth, projectID int64) (sheets []*EkipSheet, canWrite bool, allowed bool, err error) {
	canRead, canWrite, err := ekipSheetProjectAccess(s, a, projectID)
	if err != nil || !canRead {
		return nil, false, false, err
	}
	sheets = []*EkipSheet{}
	err = s.Where("project_id = ?", projectID).OrderBy("id asc").Find(&sheets)
	return sheets, canWrite, true, err
}

// CreateEkipSheet adds an empty sheet to a project.
func CreateEkipSheet(s *xorm.Session, a web.Auth, projectID int64, title string) (*EkipSheet, error) {
	_, canWrite, err := ekipSheetProjectAccess(s, a, projectID)
	if err != nil {
		return nil, err
	}
	if !canWrite {
		return nil, ErrGenericForbidden{}
	}
	title, err = ekipSheetCleanTitle(title)
	if err != nil {
		return nil, err
	}
	u, _ := user.GetFromAuth(a)
	sheet := &EkipSheet{ProjectID: projectID, Title: title, Rows: ekipSheetDefaultRows, Cols: ekipSheetDefaultCols, CreatedByID: u.ID}
	_, err = s.Insert(sheet)
	return sheet, err
}

// UpdateEkipSheet renames a sheet or changes its size and column widths.
func UpdateEkipSheet(s *xorm.Session, sheet *EkipSheet, title string, rows, cols int, meta string) error {
	clean, err := ekipSheetCleanTitle(title)
	if err != nil {
		return err
	}
	if rows < 1 || rows > ekipSheetMaxRows || cols < 1 || cols > ekipSheetMaxCols {
		return ErrEkipSheetInvalid
	}
	if err := ekipSheetCheckMeta(meta); err != nil {
		return err
	}
	sheet.Title, sheet.Rows, sheet.Cols, sheet.Meta = clean, rows, cols, meta
	_, err = s.ID(sheet.ID).Cols("title", "rows", "cols", "meta").Update(sheet)
	return err
}

// EkipSheetStructureOp names a row or column insertion or deletion.
type EkipSheetStructureOp string

const (
	EkipSheetInsertRows    EkipSheetStructureOp = "insert_rows"
	EkipSheetDeleteRows    EkipSheetStructureOp = "delete_rows"
	EkipSheetInsertColumns EkipSheetStructureOp = "insert_columns"
	EkipSheetDeleteColumns EkipSheetStructureOp = "delete_columns"
)

// ChangeEkipSheetStructure inserts or deletes `count` rows or columns starting at `index`, moving the cells and
// their history after it, and bumps the revision so every open copy of the sheet reloads.
func ChangeEkipSheetStructure(s *xorm.Session, sheet *EkipSheet, op EkipSheetStructureOp, index, count int) error {
	// Bumping the revision first locks the sheet row, so two structure changes or edits run one after the other
	// and the sizes below are current.
	if _, err := s.Exec("UPDATE ekip_sheets SET revision = revision + 1 WHERE id = ?", sheet.ID); err != nil {
		return err
	}
	current, err := ekipSheetGet(s, sheet.ID)
	if err != nil {
		return err
	}
	*sheet = *current
	column, size, limit := "row_index", sheet.Rows, ekipSheetMaxRows
	if op == EkipSheetInsertColumns || op == EkipSheetDeleteColumns {
		column, size, limit = "col_index", sheet.Cols, ekipSheetMaxCols
	}
	inserting := op == EkipSheetInsertRows || op == EkipSheetInsertColumns
	if op != EkipSheetInsertRows && op != EkipSheetDeleteRows && op != EkipSheetInsertColumns && op != EkipSheetDeleteColumns {
		return ErrEkipSheetInvalid
	}
	if count < 1 || index < 0 || (inserting && (index > size || size+count > limit)) ||
		(!inserting && (index+count > size || size-count < 1)) {
		return ErrEkipSheetInvalid
	}

	shift := count
	if !inserting {
		shift = -count
		if _, err := s.Where("sheet_id = ? AND "+column+" >= ? AND "+column+" < ?", sheet.ID, index, index+count).Delete(&EkipSheetCell{}); err != nil {
			return err
		}
		if _, err := s.Where("sheet_id = ? AND "+column+" >= ? AND "+column+" < ?", sheet.ID, index, index+count).Delete(&EkipSheetChange{}); err != nil {
			return err
		}
	}
	from := index
	if !inserting {
		from = index + count
	}
	// Two steps through negative numbers, because the unique (sheet,row,col) index is checked row by row while
	// cells move and a cell could briefly land on its neighbour's place.
	if _, err := s.Exec("UPDATE ekip_sheet_cells SET "+column+" = -("+column+" + ?) - 1 WHERE sheet_id = ? AND "+column+" >= ?", shift, sheet.ID, from); err != nil {
		return err
	}
	if _, err := s.Exec("UPDATE ekip_sheet_cells SET "+column+" = -"+column+" - 1 WHERE sheet_id = ? AND "+column+" < 0", sheet.ID); err != nil {
		return err
	}
	if _, err := s.Exec("UPDATE ekip_sheet_changes SET "+column+" = "+column+" + ? WHERE sheet_id = ? AND "+column+" >= ?", shift, sheet.ID, from); err != nil {
		return err
	}

	if column == "row_index" {
		sheet.Rows = size + shift
	} else {
		sheet.Cols = size + shift
	}
	_, err = s.ID(sheet.ID).Cols("rows", "cols").Update(sheet)
	return err
}

// DeleteEkipSheet removes a sheet with its cells and history.
func DeleteEkipSheet(s *xorm.Session, sheet *EkipSheet) error {
	if _, err := s.Where("sheet_id = ?", sheet.ID).Delete(&EkipSheetCell{}); err != nil {
		return err
	}
	if _, err := s.Where("sheet_id = ?", sheet.ID).Delete(&EkipSheetChange{}); err != nil {
		return err
	}
	_, err := s.ID(sheet.ID).Delete(&EkipSheet{})
	return err
}

// deleteEkipSheetsOfProject removes every sheet of a project that is being deleted for good.
func deleteEkipSheetsOfProject(s *xorm.Session, projectID int64) error {
	sheets := []*EkipSheet{}
	if err := s.Where("project_id = ?", projectID).Find(&sheets); err != nil {
		return err
	}
	for _, sheet := range sheets {
		if err := DeleteEkipSheet(s, sheet); err != nil {
			return err
		}
	}
	return nil
}

// EkipSheetCells returns the cells changed after revision `since`; since 0 returns the whole sheet.
func EkipSheetCells(s *xorm.Session, sheetID, since int64) ([]*EkipSheetCell, error) {
	cells := []*EkipSheetCell{}
	q := s.Where("sheet_id = ?", sheetID)
	if since > 0 {
		q = q.And("revision > ?", since)
	} else {
		q = q.And("(value <> '' OR style <> '')")
	}
	err := q.OrderBy("row_index asc, col_index asc").Find(&cells)
	return cells, err
}

// ApplyEkipSheetEdits stores a batch of cell edits under one new revision and records each real change in the history.
func ApplyEkipSheetEdits(s *xorm.Session, a web.Auth, sheet *EkipSheet, edits []EkipSheetCellEdit) (int64, error) {
	if len(edits) == 0 || len(edits) > ekipSheetMaxBatch {
		return 0, ErrEkipSheetInvalid
	}
	u, err := user.GetFromAuth(a)
	if err != nil {
		return 0, err
	}
	for _, e := range edits {
		if e.Row < 0 || e.Col < 0 || e.Row >= ekipSheetMaxRows || e.Col >= ekipSheetMaxCols || len(e.Value) > ekipSheetMaxValue || !utf8.ValidString(e.Value) {
			return 0, ErrEkipSheetInvalid
		}
	}

	// The update both bumps and locks the sheet row, so concurrent batches get distinct, ordered revisions.
	if _, err := s.Exec("UPDATE ekip_sheets SET revision = revision + 1, updated = ? WHERE id = ?", time.Now(), sheet.ID); err != nil {
		return 0, err
	}
	fresh, err := ekipSheetGet(s, sheet.ID)
	if err != nil {
		return 0, err
	}
	revision := fresh.Revision

	grow := false
	for _, e := range edits {
		cell := &EkipSheetCell{}
		has, err := s.Where("sheet_id = ? AND row_index = ? AND col_index = ?", sheet.ID, e.Row, e.Col).Get(cell)
		if err != nil {
			return 0, err
		}
		old := ""
		if has {
			old = cell.Value
		}
		if old == e.Value {
			continue
		}
		if has {
			cell.Value, cell.Revision, cell.UpdatedByID = e.Value, revision, u.ID
			if _, err := s.ID(cell.ID).Cols("value", "revision", "updated_by_id", "updated").Update(cell); err != nil {
				return 0, err
			}
		} else {
			cell = &EkipSheetCell{SheetID: sheet.ID, Row: e.Row, Col: e.Col, Value: e.Value, Revision: revision, UpdatedByID: u.ID}
			if _, err := s.Insert(cell); err != nil {
				return 0, err
			}
		}
		change := &EkipSheetChange{SheetID: sheet.ID, Row: e.Row, Col: e.Col, OldValue: old, NewValue: e.Value, UserID: u.ID, Revision: revision}
		if _, err := s.Insert(change); err != nil {
			return 0, err
		}
		if e.Row >= fresh.Rows {
			fresh.Rows, grow = e.Row+1, true
		}
		if e.Col >= fresh.Cols {
			fresh.Cols, grow = e.Col+1, true
		}
	}
	if grow {
		if _, err := s.ID(sheet.ID).Cols("rows", "cols").Update(fresh); err != nil {
			return 0, err
		}
	}
	return revision, nil
}

// ApplyEkipSheetStyles stores the formatting of cells under one new revision. Formatting is not part of the history.
func ApplyEkipSheetStyles(s *xorm.Session, a web.Auth, sheet *EkipSheet, edits []EkipSheetStyleEdit) (int64, error) {
	if len(edits) == 0 || len(edits) > ekipSheetMaxBatch {
		return 0, ErrEkipSheetInvalid
	}
	u, err := user.GetFromAuth(a)
	if err != nil {
		return 0, err
	}
	for _, e := range edits {
		if e.Row < 0 || e.Col < 0 || e.Row >= sheet.Rows || e.Col >= sheet.Cols || !ekipSheetValidStyle(e.Style) {
			return 0, ErrEkipSheetInvalid
		}
	}
	if _, err := s.Exec("UPDATE ekip_sheets SET revision = revision + 1, updated = ? WHERE id = ?", time.Now(), sheet.ID); err != nil {
		return 0, err
	}
	fresh, err := ekipSheetGet(s, sheet.ID)
	if err != nil {
		return 0, err
	}
	for _, e := range edits {
		cell := &EkipSheetCell{}
		has, err := s.Where("sheet_id = ? AND row_index = ? AND col_index = ?", sheet.ID, e.Row, e.Col).Get(cell)
		if err != nil {
			return 0, err
		}
		switch {
		case has && cell.Style == e.Style:
			continue
		case has:
			cell.Style, cell.Revision, cell.UpdatedByID = e.Style, fresh.Revision, u.ID
			if _, err := s.ID(cell.ID).Cols("style", "revision", "updated_by_id", "updated").Update(cell); err != nil {
				return 0, err
			}
		case e.Style != "":
			cell = &EkipSheetCell{SheetID: sheet.ID, Row: e.Row, Col: e.Col, Style: e.Style, Revision: fresh.Revision, UpdatedByID: u.ID}
			if _, err := s.Insert(cell); err != nil {
				return 0, err
			}
		}
	}
	return fresh.Revision, nil
}

// EkipSheetHistory returns the latest changes, optionally for one cell, newest first, with the names of who made them.
func EkipSheetHistory(s *xorm.Session, sheetID int64, row, col int) ([]*EkipSheetChange, map[int64]*EkipSheetUser, error) {
	changes := []*EkipSheetChange{}
	q := s.Where("sheet_id = ?", sheetID)
	if row >= 0 && col >= 0 {
		q = q.And("row_index = ? AND col_index = ?", row, col)
	}
	if err := q.OrderBy("id desc").Limit(ekipSheetHistoryLength).Find(&changes); err != nil {
		return nil, nil, err
	}
	ids := make([]int64, 0, len(changes))
	seen := map[int64]bool{}
	for _, c := range changes {
		if !seen[c.UserID] {
			seen[c.UserID] = true
			ids = append(ids, c.UserID)
		}
	}
	people := map[int64]*EkipSheetUser{}
	if len(ids) > 0 {
		found, err := user.GetUsersByIDs(s, ids)
		if err != nil {
			return nil, nil, err
		}
		for id, u := range found {
			people[id] = &EkipSheetUser{ID: id, Name: u.GetName(), Username: u.Username}
		}
	}
	return changes, people, nil
}
