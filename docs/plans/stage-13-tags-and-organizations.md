# Stage 13: lists that administrators manage, tags, disclosures, relations and organizations

Asked for by the user on 2026-12-26. Branch `stage-13-tags-and-organizations`, on top of stage 12.

## Decisions

- **One table for four lists** (`tags` in catalog): loaders, Minecraft versions, categories and disclosures.
  They are managed alike, by administrators, at `/admin/tags` through `/v1/tags`. Nothing about them is
  in the code of the web app any more.
- **Order**: `position`, then the name; Minecraft versions with the same position sort by number, newest first.
- **A new version of a project** can only name loaders and Minecraft versions that are in the lists.
- **Changing an id** changes it wherever it is used. **Deleting** a loader or Minecraft version takes it
  off the lists; what was published with it keeps it, because published versions never change. Deleting a
  category or disclosure takes it from the projects.
- **Icons** are SVG. Catalog rebuilds them from a short list of shapes and attributes, so nothing in them
  can run or load anything, and the web app may put them into the page. The first ones are our own simple
  drawings of what each loader is named after; an administrator can replace them by the official logos.
- **Categories and disclosures** belong to the project, set by a maintainer; up to three categories are
  featured. A disclosure can carry a note. Search filters by category.
- **Relations** stay on the version (`version_dependencies`), since one version may need what another does
  not. New: what a project needs is on its first page, `depends_on` lists what is built on it, and the form
  finds projects by name.
- **Organizations** are part of catalog, which owns projects and roles; no new service. A member has the same
  role in every project of the organization, or their own role there if that is higher (view `project_team`).
  Revenue shares stay with the members of each project. Only an owner of the project can bring it in.
- **Its picture** goes through the file service like a project's, with the purpose `organization_icon`.
- **Seasons** (asked for on the same day): one row in catalog, `GET`/`PATCH /v1/season`. One season is on at a
  time. An administrator turns it on and off by hand, or turns on a schedule: each season has a first and a
  last day, periods do not overlap, days in none of them have no season, and the day is that of UTC. The
  choice by hand is kept and counts again once the schedule is off. It dresses the whole
  site: scenery, panels, dialogs, menus, buttons, the mark, the home page and the fox (`FoxBody.svelte`).
  Brand marks of sign-in providers and the icon of the browser tab stay. The colours are variables in `app.css`, `season.test.ts` holds text on them to 4.5:1. What falls can be stopped by each
  visitor, and does not move for those who ask their device for less motion.

## Tasks

- [x] A catalog: tags, categories, disclosures, `depends_on`
- [x] B catalog and file: organizations and their pictures
- [x] C search: categories
- [x] D web: `/admin/tags`, filters with "More", icons, tags and disclosures, relations
- [x] E web: organizations
- [x] G seasons
- [x] F sample data, tests, docs
