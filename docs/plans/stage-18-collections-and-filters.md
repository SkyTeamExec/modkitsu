# Stage 18: followers, collections, filters for each type

Asked for by the user on 2026-12-27: show how many follow a project, a heart for following and a bookmark
for collections that can be shared; dialogs in place of forms on the pages of administrators; more about a
version on its page; full lists of loaders, versions and categories, with a filter that suits each type.

## Decisions

- **A heart follows, a bookmark collects.** Following brings news of new versions. A collection keeps projects
  together. They are different wishes, so they have different marks.
- **A collection is private at first.** Its owner can make it unlisted (whoever has the link) or public (also
  on the profile). To everybody else a private one looks like one that does not exist. Moderators can delete
  one that others can see. Deleting the account deletes its collections.
- **Shaders are a type of their own**, with their own loaders (Iris, OptiFine, Canvas, Vanilla).
- **A category has a heading**, such as "Resolution" for resource packs or "Performance impact" for shaders.
  The filter makes one section of each heading, so a new section needs an entry in `/admin/tags`, no code.
- **Any within a section, all across sections.** `16x` or `32x`, and also `Realistic`. Every loader and
  category can be left out as well. Changing the type drops what the new type does not have.
- **Each choice shows how many projects it would give.** The numbers come with the results from Meilisearch in
  one request. A section does not narrow its own numbers. There are none while words are ranked by relevance,
  because half of those results come from meaning, which cannot be counted.
- **`depends_on` finds what builds on a project**, by its name or its link.
- **Icons are our own drawings.** The names of the loaders and categories are the usual ones of the community.
- **The page of a version** leads with what changed and what it runs on. The snippet for Gradle uses the
  public download address as an Ivy repository; there is no Maven repository.
- **Lists, people and the settlements** are read on the page and changed in a dialog. Each dialog has an
  address (`?new`, `?edit=`, `?role=`), so it also works without scripts.

## After upgrading

Run `search reindex` once: projects indexed earlier do not know what they depend on
(`docs/development.md`, Search).

## Tasks

- [x] A community: collections, counts of followers; catalog: shaders, headings, the full lists; search: facets, leaving out, `depends_on`
- [x] B web: heart, bookmark, collections, new cards, filters, the page of a version, dialogs for administrators, order of the menu of a project
- [x] C the content of every pill, badge and button measured on 47 pages, wide and narrow
- [x] D tests in a browser, the Gradle snippet with a real Gradle, docs, changelog
