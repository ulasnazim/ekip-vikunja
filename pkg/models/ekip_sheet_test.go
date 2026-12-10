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
	"github.com/ThreeDotsLabs/watermill/message"

	"strings"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixtures: user 1 owns project 1, may only read project 3 and has no access to project 2.

func TestEkipSheet_CreateNeedsWriteAccess(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	sheet, err := CreateEkipSheet(s, u, 1, "  Müşteri listesi  ")
	require.NoError(t, err)
	assert.Equal(t, "Müşteri listesi", sheet.Title)
	assert.Equal(t, ekipSheetDefaultRows, sheet.Rows)

	_, err = CreateEkipSheet(s, u, 3, "Read only")
	assert.True(t, IsErrGenericForbidden(err))

	_, err = CreateEkipSheet(s, u, 1, "   ")
	assert.ErrorIs(t, err, ErrEkipSheetInvalid)
}

func TestEkipSheet_NoAccessToForeignProject(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()

	owner := &user.User{ID: 3}
	sheet, err := CreateEkipSheet(s, owner, 2, "Private")
	require.NoError(t, err)

	stranger := &user.User{ID: 1}
	_, canRead, canWrite, err := EkipSheetAccess(s, stranger, sheet.ID)
	if err == nil {
		assert.False(t, canRead)
		assert.False(t, canWrite)
	}
	_, _, allowed, _ := EkipSheetsForProject(s, stranger, 2)
	assert.False(t, allowed)
}

func TestEkipSheet_EditsKeepOtherCellsAndHistory(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	sheet, err := CreateEkipSheet(s, u, 1, "Kurulum")
	require.NoError(t, err)

	rev1, err := ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{{Row: 0, Col: 0, Value: "Araç"}, {Row: 0, Col: 1, Value: "Tarih"}})
	require.NoError(t, err)
	rev2, err := ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{{Row: 0, Col: 1, Value: "Gün"}, {Row: 0, Col: 0, Value: "Araç"}})
	require.NoError(t, err)
	assert.Greater(t, rev2, rev1)

	all, err := EkipSheetCells(s, sheet.ID, 0)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, "Araç", all[0].Value)
	assert.Equal(t, "Gün", all[1].Value)

	changed, err := EkipSheetCells(s, sheet.ID, rev1)
	require.NoError(t, err)
	require.Len(t, changed, 1, "an unchanged value must not count as a change")
	assert.Equal(t, 1, changed[0].Col)

	history, people, err := EkipSheetHistory(s, sheet.ID, 0, 1)
	require.NoError(t, err)
	require.Len(t, history, 2)
	assert.Equal(t, "Tarih", history[0].OldValue)
	assert.Equal(t, "Gün", history[0].NewValue)
	assert.Contains(t, people, int64(1))

	everything, _, err := EkipSheetHistory(s, sheet.ID, -1, -1)
	require.NoError(t, err)
	assert.Len(t, everything, 3)
}

func TestEkipSheet_ClearingACellIsSentToOthers(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	sheet, err := CreateEkipSheet(s, u, 1, "Notlar")
	require.NoError(t, err)
	rev1, err := ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{{Row: 2, Col: 2, Value: "not"}})
	require.NoError(t, err)
	_, err = ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{{Row: 2, Col: 2, Value: ""}})
	require.NoError(t, err)

	changed, err := EkipSheetCells(s, sheet.ID, rev1)
	require.NoError(t, err)
	require.Len(t, changed, 1)
	assert.Empty(t, changed[0].Value)

	full, err := EkipSheetCells(s, sheet.ID, 0)
	require.NoError(t, err)
	assert.Empty(t, full, "a full load leaves out empty cells")
}

func TestEkipSheet_RejectsBadEdits(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	sheet, err := CreateEkipSheet(s, u, 1, "Limits")
	require.NoError(t, err)
	for _, bad := range [][]EkipSheetCellEdit{
		{},
		{{Row: -1, Col: 0, Value: "x"}},
		{{Row: 0, Col: ekipSheetMaxCols, Value: "x"}},
		{{Row: 0, Col: 0, Value: strings.Repeat("x", ekipSheetMaxValue+1)}},
	} {
		_, err := ApplyEkipSheetEdits(s, u, sheet, bad)
		assert.ErrorIs(t, err, ErrEkipSheetInvalid)
	}
}

func TestEkipSheet_GrowsWhenWritingPastTheEdge(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	sheet, err := CreateEkipSheet(s, u, 1, "Grow")
	require.NoError(t, err)
	_, err = ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{{Row: 120, Col: 20, Value: "x"}})
	require.NoError(t, err)
	fresh, err := ekipSheetGet(s, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, 121, fresh.Rows)
	assert.Equal(t, 21, fresh.Cols)
}

func TestEkipSheet_DeleteRemovesCellsAndHistory(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	sheet, err := CreateEkipSheet(s, u, 1, "Temp")
	require.NoError(t, err)
	_, err = ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{{Row: 0, Col: 0, Value: "x"}})
	require.NoError(t, err)
	require.NoError(t, DeleteEkipSheet(s, sheet))

	_, err = ekipSheetGet(s, sheet.ID)
	assert.ErrorIs(t, err, ErrEkipSheetNotFound)
	cells, _ := s.Where("sheet_id = ?", sheet.ID).Count(&EkipSheetCell{})
	changes, _ := s.Where("sheet_id = ?", sheet.ID).Count(&EkipSheetChange{})
	assert.Zero(t, cells)
	assert.Zero(t, changes)
}

func TestEkipSheet_ProjectDeletionRemovesSheets(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	sheet, err := CreateEkipSheet(s, u, 1, "Goes with the project")
	require.NoError(t, err)
	_, err = ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{{Row: 0, Col: 0, Value: "x"}})
	require.NoError(t, err)
	require.NoError(t, deleteEkipSheetsOfProject(s, 1))

	left, _ := s.Where("project_id = ?", 1).Count(&EkipSheet{})
	cells, _ := s.Where("sheet_id = ?", sheet.ID).Count(&EkipSheetCell{})
	assert.Zero(t, left)
	assert.Zero(t, cells)
}

func TestEkipSheet_InsertAndDeleteRowsAndColumns(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	sheet, err := CreateEkipSheet(s, u, 1, "Structure")
	require.NoError(t, err)
	_, err = ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{
		{Row: 0, Col: 0, Value: "r0"}, {Row: 1, Col: 0, Value: "r1"}, {Row: 2, Col: 0, Value: "r2"},
		{Row: 0, Col: 1, Value: "c1"},
	})
	require.NoError(t, err)
	valueAt := func(row, col int) string {
		cell := &EkipSheetCell{}
		has, err := s.Where("sheet_id = ? AND row_index = ? AND col_index = ?", sheet.ID, row, col).Get(cell)
		require.NoError(t, err)
		if !has {
			return ""
		}
		return cell.Value
	}

	revision := sheet.Revision
	require.NoError(t, ChangeEkipSheetStructure(s, sheet, EkipSheetInsertRows, 1, 2))
	assert.Equal(t, ekipSheetDefaultRows+2, sheet.Rows)
	assert.Greater(t, sheet.Revision, revision)
	assert.Equal(t, "r0", valueAt(0, 0))
	assert.Empty(t, valueAt(1, 0))
	assert.Equal(t, "r1", valueAt(3, 0))
	assert.Equal(t, "r2", valueAt(4, 0))
	history, _, err := EkipSheetHistory(s, sheet.ID, 3, 0)
	require.NoError(t, err)
	assert.Len(t, history, 1, "history follows the moved cell")

	require.NoError(t, ChangeEkipSheetStructure(s, sheet, EkipSheetDeleteRows, 3, 1))
	assert.Equal(t, "r2", valueAt(3, 0))
	assert.Equal(t, ekipSheetDefaultRows+1, sheet.Rows)

	require.NoError(t, ChangeEkipSheetStructure(s, sheet, EkipSheetInsertColumns, 0, 1))
	assert.Equal(t, "r0", valueAt(0, 1))
	assert.Equal(t, "c1", valueAt(0, 2))
	require.NoError(t, ChangeEkipSheetStructure(s, sheet, EkipSheetDeleteColumns, 0, 2))
	assert.Equal(t, "c1", valueAt(0, 0))
	assert.Equal(t, ekipSheetDefaultCols-1, sheet.Cols)
}

func TestEkipSheet_StructureRejectsBadRequests(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}
	sheet, err := CreateEkipSheet(s, u, 1, "Bounds")
	require.NoError(t, err)

	for _, tc := range []struct {
		op           EkipSheetStructureOp
		index, count int
	}{
		{"drop_table", 0, 1},
		{EkipSheetInsertRows, -1, 1},
		{EkipSheetInsertRows, 0, 0},
		{EkipSheetInsertRows, ekipSheetDefaultRows + 1, 1},
		{EkipSheetInsertColumns, 0, ekipSheetMaxCols},
		{EkipSheetDeleteRows, 0, ekipSheetDefaultRows},
		{EkipSheetDeleteColumns, ekipSheetDefaultCols - 1, 2},
	} {
		assert.ErrorIs(t, ChangeEkipSheetStructure(s, sheet, tc.op, tc.index, tc.count), ErrEkipSheetInvalid, "%v %d %d", tc.op, tc.index, tc.count)
	}
}

func TestEkipSheet_Styles(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}
	sheet, err := CreateEkipSheet(s, u, 1, "Styles")
	require.NoError(t, err)

	_, err = ApplyEkipSheetStyles(s, u, sheet, []EkipSheetStyleEdit{{Row: 2, Col: 1, Style: "b;i;c:#c0392b;f:#fff3bf;a:c"}})
	require.NoError(t, err)
	cells, err := EkipSheetCells(s, sheet.ID, 0)
	require.NoError(t, err)
	require.Len(t, cells, 1, "a formatted empty cell is part of the sheet")
	assert.Equal(t, "b;i;c:#c0392b;f:#fff3bf;a:c", cells[0].Style)

	_, err = ApplyEkipSheetEdits(s, u, sheet, []EkipSheetCellEdit{{Row: 2, Col: 1, Value: "x"}})
	require.NoError(t, err)
	require.NoError(t, ChangeEkipSheetStructure(s, sheet, EkipSheetInsertRows, 0, 1))
	cells, _ = EkipSheetCells(s, sheet.ID, 0)
	require.Len(t, cells, 1)
	assert.Equal(t, 3, cells[0].Row, "formatting moves with its cell")
	assert.Equal(t, "x", cells[0].Value, "formatting does not touch the value")
	assert.Equal(t, "b;i;c:#c0392b;f:#fff3bf;a:c", cells[0].Style)

	for _, bad := range []string{"color:red", "b;;i", "c:#C0392B", "f:url(x)", "c:#123456;expression(alert(1))", "B"} {
		_, err = ApplyEkipSheetStyles(s, u, sheet, []EkipSheetStyleEdit{{Row: 0, Col: 0, Style: bad}})
		assert.ErrorIs(t, err, ErrEkipSheetInvalid, bad)
	}
}

func TestEkipEvents_OnlyReadableProjects(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()

	require.NoError(t, (&EkipRecordEvent{Kind: EkipEventTaskCreated}).Handle(message.NewMessage("1", []byte(`{"task":{"id":1,"project_id":1},"doer":{"id":1}}`))))
	require.NoError(t, (&EkipRecordEvent{Kind: EkipEventTaskComment}).Handle(message.NewMessage("2", []byte(`{"task":{"id":1,"project_id":1},"doer":{"id":1},"comment":{"id":1}}`))))
	// Task 13 is in project 2, which user 1 cannot read.
	require.NoError(t, (&EkipRecordEvent{Kind: EkipEventTaskCreated}).Handle(message.NewMessage("3", []byte(`{"task":{"id":13,"project_id":2},"doer":{"id":2}}`))))

	list, err := EkipEventsAfter(s, &user.User{ID: 1}, 0)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, EkipEventTaskCreated, list[0].Kind)
	assert.Equal(t, "user1", list[0].Doer)
	assert.Equal(t, EkipEventTaskComment, list[1].Kind)
	assert.NotEmpty(t, list[1].Comment)

	later, err := EkipEventsAfter(s, &user.User{ID: 1}, list[1].ID)
	require.NoError(t, err)
	assert.Empty(t, later)
}
