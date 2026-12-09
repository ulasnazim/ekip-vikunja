# Ekip: a modified Vikunja

This is Vikunja 2.8.0 (https://github.com/go-vikunja/vikunja, AGPL-3.0-or-later) with changes for the instance at
team.ulasnazim.com. The licence is unchanged; this repository is the source offered to that instance's users.

Changes live on the `ekip` branch, on top of the upstream tag `v2.8.0`:

- `frontend/src/styles/ekip.css`: the house theme (glass surfaces, one accent, bordered field cells, chips for
  project, date, priority and state). Rule: no panel may clip an open list, menu or calendar.
- Turkish texts for the trash screens, missing upstream.
- A separate class for each priority level, so "Acil" and "Yüksek" look different.
- The footer link points to this repository.
- A TR/EN switch in the top bar.
- Sheets: a "Sheets" tab on every project with shared grids (jspreadsheet CE + jsuites, MIT). Backend in
  `pkg/models/ekip_sheet.go` and `pkg/routes/api/v1/ekip_sheets.go` (routes `/api/v1/.../ekip-sheets`), tables
  `ekip_sheets`, `ekip_sheet_cells`, `ekip_sheet_changes` (migration 20261210090000). Each cell edit is saved under a
  sheet revision; clients poll every 3 s for newer revisions; every change is kept with user and time.

Build: `docker build -t ekip-vikunja:<tag> --build-arg RELEASE_VERSION=<tag> .`

Updating from upstream is a deliberate step: read the upstream changes, merge what is useful into `ekip`, then run
the screen and pop-up checks kept with the deployment before switching the running image.
