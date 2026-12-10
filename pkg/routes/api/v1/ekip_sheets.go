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

package v1

// Ekip: HTTP handlers for shared sheets. Every handler checks the caller's permission on the sheet's project first.

import (
	"errors"
	"net/http"
	"strconv"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/auth"
	"code.vikunja.io/api/pkg/web"

	"github.com/labstack/echo/v5"
	"xorm.io/xorm"
)

type ekipSheetBody struct {
	Title string `json:"title"`
	Rows  int    `json:"rows"`
	Cols  int    `json:"cols"`
	Meta  string `json:"meta"`
}

type ekipSheetEditsBody struct {
	Edits []models.EkipSheetCellEdit `json:"edits"`
}

func ekipPathID(c *echo.Context, name string) (int64, error) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id < 1 {
		return 0, echo.NewHTTPError(http.StatusBadRequest, "invalid id")
	}
	return id, nil
}

// ekipSheetError turns the sheet errors into the HTTP answers the frontend expects.
func ekipSheetError(err error) error {
	switch {
	case errors.Is(err, models.ErrEkipSheetNotFound):
		return echo.NewHTTPError(http.StatusNotFound, "The sheet does not exist.")
	case errors.Is(err, models.ErrEkipSheetInvalid):
		return echo.NewHTTPError(http.StatusBadRequest, "The request is not valid.")
	case models.IsErrGenericForbidden(err):
		return echo.NewHTTPError(http.StatusForbidden, "You are not allowed to do this.")
	}
	return err
}

// ekipSheetWithAccess opens a session, authenticates and loads the sheet named in the path.
func ekipSheetWithAccess(c *echo.Context, needWrite bool) (*xorm.Session, web.Auth, *models.EkipSheet, error) {
	a, err := auth.GetAuthFromClaims(c)
	if err != nil {
		return nil, nil, nil, err
	}
	if _, isShare := a.(*models.LinkSharing); isShare {
		return nil, nil, nil, echo.ErrForbidden
	}
	id, err := ekipPathID(c, "sheet")
	if err != nil {
		return nil, nil, nil, err
	}
	s := db.NewSession()
	sheet, canRead, canWrite, err := models.EkipSheetAccess(s, a, id)
	if err != nil {
		s.Close()
		return nil, nil, nil, ekipSheetError(err)
	}
	if !canRead {
		s.Close()
		return nil, nil, nil, ekipSheetError(models.ErrEkipSheetNotFound)
	}
	if needWrite && !canWrite {
		s.Close()
		return nil, nil, nil, ekipSheetError(models.ErrGenericForbidden{})
	}
	return s, a, sheet, nil
}

func ekipCommit(c *echo.Context, s *xorm.Session, status int, body any) error {
	if err := s.Commit(); err != nil {
		_ = s.Rollback()
		return err
	}
	return c.JSON(status, body)
}

// ListEkipSheets lists the sheets of a project. GET /projects/:project/ekip-sheets
func ListEkipSheets(c *echo.Context) error {
	a, err := auth.GetAuthFromClaims(c)
	if err != nil {
		return err
	}
	if _, isShare := a.(*models.LinkSharing); isShare {
		return echo.ErrForbidden
	}
	projectID, err := ekipPathID(c, "project")
	if err != nil {
		return err
	}
	s := db.NewSession()
	defer s.Close()
	sheets, canWrite, allowed, err := models.EkipSheetsForProject(s, a, projectID)
	if err != nil {
		return ekipSheetError(err)
	}
	if !allowed {
		return ekipSheetError(models.ErrEkipSheetNotFound)
	}
	return c.JSON(http.StatusOK, map[string]any{"sheets": sheets, "can_write": canWrite})
}

// CreateEkipSheet adds a sheet to a project. PUT /projects/:project/ekip-sheets
func CreateEkipSheet(c *echo.Context) error {
	a, err := auth.GetAuthFromClaims(c)
	if err != nil {
		return err
	}
	if _, isShare := a.(*models.LinkSharing); isShare {
		return echo.ErrForbidden
	}
	projectID, err := ekipPathID(c, "project")
	if err != nil {
		return err
	}
	var body ekipSheetBody
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid body")
	}
	s := db.NewSession()
	defer s.Close()
	sheet, err := models.CreateEkipSheet(s, a, projectID, body.Title)
	if err != nil {
		_ = s.Rollback()
		return ekipSheetError(err)
	}
	return ekipCommit(c, s, http.StatusCreated, sheet)
}

// GetEkipSheet returns a sheet with its cells; with ?since=N only the cells changed after revision N.
// GET /ekip-sheets/:sheet
func GetEkipSheet(c *echo.Context) error {
	s, a, sheet, err := ekipSheetWithAccess(c, false)
	if err != nil {
		return err
	}
	defer s.Close()
	since, _ := strconv.ParseInt(c.QueryParam("since"), 10, 64)
	cells, err := models.EkipSheetCells(s, sheet.ID, since)
	if err != nil {
		return err
	}
	_, _, canWrite, err := models.EkipSheetAccess(s, a, sheet.ID)
	if err != nil {
		return ekipSheetError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"sheet": sheet, "cells": cells, "can_write": canWrite})
}

// UpdateEkipSheet renames a sheet or changes its size. POST /ekip-sheets/:sheet
func UpdateEkipSheet(c *echo.Context) error {
	s, _, sheet, err := ekipSheetWithAccess(c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	var body ekipSheetBody
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid body")
	}
	if err := models.UpdateEkipSheet(s, sheet, body.Title, body.Rows, body.Cols, body.Meta); err != nil {
		_ = s.Rollback()
		return ekipSheetError(err)
	}
	return ekipCommit(c, s, http.StatusOK, sheet)
}

// DeleteEkipSheet removes a sheet. DELETE /ekip-sheets/:sheet
func DeleteEkipSheet(c *echo.Context) error {
	s, _, sheet, err := ekipSheetWithAccess(c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := models.DeleteEkipSheet(s, sheet); err != nil {
		_ = s.Rollback()
		return err
	}
	return ekipCommit(c, s, http.StatusOK, models.Message{Message: "Successfully deleted."})
}

// EditEkipSheetCells stores cell edits. POST /ekip-sheets/:sheet/cells
func EditEkipSheetCells(c *echo.Context) error {
	s, a, sheet, err := ekipSheetWithAccess(c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	var body ekipSheetEditsBody
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid body")
	}
	revision, err := models.ApplyEkipSheetEdits(s, a, sheet, body.Edits)
	if err != nil {
		_ = s.Rollback()
		return ekipSheetError(err)
	}
	return ekipCommit(c, s, http.StatusOK, map[string]any{"revision": revision})
}

type ekipSheetStylesBody struct {
	Styles []models.EkipSheetStyleEdit `json:"styles"`
}

// EditEkipSheetStyles sets cell formatting. POST /ekip-sheets/:sheet/styles
func EditEkipSheetStyles(c *echo.Context) error {
	s, a, sheet, err := ekipSheetWithAccess(c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	var body ekipSheetStylesBody
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid body")
	}
	revision, err := models.ApplyEkipSheetStyles(s, a, sheet, body.Styles)
	if err != nil {
		_ = s.Rollback()
		return ekipSheetError(err)
	}
	return ekipCommit(c, s, http.StatusOK, map[string]any{"revision": revision})
}

type ekipSheetStructureBody struct {
	Op    models.EkipSheetStructureOp `json:"op"`
	Index int                         `json:"index"`
	Count int                         `json:"count"`
}

// ChangeEkipSheetStructure inserts or deletes rows or columns. POST /ekip-sheets/:sheet/structure
func ChangeEkipSheetStructure(c *echo.Context) error {
	s, _, sheet, err := ekipSheetWithAccess(c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	var body ekipSheetStructureBody
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid body")
	}
	if err := models.ChangeEkipSheetStructure(s, sheet, body.Op, body.Index, body.Count); err != nil {
		_ = s.Rollback()
		return ekipSheetError(err)
	}
	return ekipCommit(c, s, http.StatusOK, sheet)
}

// GetEkipSheetHistory returns the latest changes; ?row=&col= limits them to one cell. GET /ekip-sheets/:sheet/history
func GetEkipSheetHistory(c *echo.Context) error {
	s, _, sheet, err := ekipSheetWithAccess(c, false)
	if err != nil {
		return err
	}
	defer s.Close()
	row, col := -1, -1
	if v, err := strconv.Atoi(c.QueryParam("row")); err == nil {
		row = v
	}
	if v, err := strconv.Atoi(c.QueryParam("col")); err == nil {
		col = v
	}
	changes, people, err := models.EkipSheetHistory(s, sheet.ID, row, col)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"changes": changes, "users": people})
}

// ListEkipEvents returns task events after ?after= in projects the caller can read, for the team chat notifier.
// GET /ekip-events
func ListEkipEvents(c *echo.Context) error {
	a, err := auth.GetAuthFromClaims(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "not signed in")
	}
	after, _ := strconv.ParseInt(c.QueryParam("after"), 10, 64)
	s := db.NewSession()
	defer s.Close()
	list, err := models.EkipEventsAfter(s, a, after)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, list)
}
