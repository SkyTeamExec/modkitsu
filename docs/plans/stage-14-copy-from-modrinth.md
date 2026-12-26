# Stage 14: copy projects from Modrinth

Asked for by the user on 2026-12-26: people copy their projects from Modrinth, after signing in with the
same account they use there, once an administrator has set up the ID and secret.

## Decisions

- **Modrinth is a sign-in provider like the others** (`MODRINTH_CLIENT_ID`, `MODRINTH_CLIENT_SECRET`), which
  also makes it linkable to an existing account. Its token is used once, for the profile, and not kept:
  what is copied is public.
- **Who owns what**: catalog asks identity for the Modrinth account of the caller (`GetModrinthID`, for
  catalog alone) and Modrinth for the owner of each project or its organization. Being on a team is not
  enough. It is checked again when copying.
- **Session only**: no API token can copy.
- **A copy is a draft**, and so is every version. Files go through quarantine and scan like uploads.
- **No review** for a submitted version whose files are all the ones Modrinth names (`versions.modrinth_files`),
  as the owner decided on 2026-12-26. What the scan finds suspicious still waits for a person, and copies do
  not count towards the three versions that make a creator established.
- **Files** are fetched by the file service (`catalog.fetch.requested.v1`), only from `cdn.modrinth.com`,
  without following redirects, and compared with the SHA-512 Modrinth names. Pictures are checked like
  uploaded ones.
- **Once per project** (`projects.modrinth_id` is unique), and the 50 newest versions. No syncing.
- **Never copied**: downloads and followers (they were not earned here), the team, links, shaders.
- **Differences**: Modrinth lets two versions share a number, here the second gets its loader as a suffix.
  Loaders with another name here are translated; Minecraft versions nobody added here are left out and named.
- **Submit all drafts**, a button on the project's page: 50 drafts one by one is no way to work.

## Tasks

- [x] A identity: Modrinth as a provider, `GetModrinthID`
- [x] B catalog: list and copy
- [x] C file: fetch
- [x] D web: `/dashboard/modrinth`, submit all, texts, guide
- [x] E tests in a browser against the stand-in
