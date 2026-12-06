# Ekip: a modified Vikunja

This is Vikunja 2.8.0 (https://github.com/go-vikunja/vikunja, AGPL-3.0-or-later) with changes for the instance at
team.ulasnazim.com. The licence is unchanged; this repository is the source offered to that instance's users.

Changes live on the `ekip` branch, on top of the upstream tag `v2.8.0`:

- `frontend/src/styles/ekip.css`: the house theme (glass surfaces, one accent, bordered field cells, chips for
  project, date, priority and state). Rule: no panel may clip an open list, menu or calendar.
- Turkish texts for the trash screens, missing upstream.
- A separate class for each priority level, so "Acil" and "Yüksek" look different.
- The footer link points to this repository.

Build: `docker build -t ekip-vikunja:<tag> --build-arg RELEASE_VERSION=<tag> .`

Updating from upstream is a deliberate step: read the upstream changes, merge what is useful into `ekip`, then run
the screen and pop-up checks kept with the deployment before switching the running image.
