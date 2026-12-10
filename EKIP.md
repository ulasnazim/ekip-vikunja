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
  Formulas are computed by `frontend/src/helpers/ekipFormula.ts`, never by the grid library's own engine (that engine
  runs cell text as JavaScript; it is switched off with `parseFormulas: false` and must stay off). Right-click menu to
  insert/delete rows and columns (`POST /ekip-sheets/:sheet/structure`, formula references follow), sort, copy,
  clear, undo a delete; search and column filters; zoom; per-cell formatting (`POST /ekip-sheets/:sheet/styles`, a
  validated code such as `b;i;a:c;c:#rrggbb;f:#rrggbb`, migration 20261210100000).
- Task event log for team chat notifications: `pkg/models/ekip_event.go`, table `ekip_events` (migration
  20261210110000), `GET /api/v1/ekip-events?after=` (only projects the caller can read).
- Tasks: assignee / priority / due date / project pickers under the add-task field; the home page lists the user's
  own open tasks by project; a "Görevler" page (`/all-tasks`) lists everyone's open tasks by project with a person
  filter; every task row has a comments button with the latest comments and a field to write one.
- Projects page groups sub-projects under their parent; side menu shows sub-projects smaller and indented.
- Reactions are removed from tasks and comments.
- Sign-in pages in the Navilo style with the Nazım & Co globe (grayscale), which is also the favicon and app icon.

Build: `docker build -t ekip-vikunja:<tag> --build-arg RELEASE_VERSION=<tag> .`

Updating from upstream is a deliberate step: read the upstream changes, merge what is useful into `ekip`, then run
the screen and pop-up checks kept with the deployment before switching the running image.
