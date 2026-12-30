# Sign-in providers and email

ModKitsu has no passwords of its own. People sign in with GitHub, Discord, Google, GitLab, Microsoft,
Modrinth or Steam, and each of those wants to know your site first: you register it there and get an **ID** and a
**secret**. One provider is enough to start; those you leave empty are not offered.

In every example, replace `example.com` with your own domain.

| Provider | Callback URL to enter there | Variables to fill in here | Gives an address for email |
| --- | --- | --- | --- |
| [GitHub](#github) | `https://example.com/v1/auth/github/callback` | `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` | yes |
| [Discord](#discord) | `https://example.com/v1/auth/discord/callback` | `DISCORD_CLIENT_ID`, `DISCORD_CLIENT_SECRET` | yes |
| [Google](#google) | `https://example.com/v1/auth/google/callback` | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | yes |
| [GitLab](#gitlab) | `https://example.com/v1/auth/gitlab/callback` | `GITLAB_CLIENT_ID`, `GITLAB_CLIENT_SECRET` | yes |
| [Microsoft](#microsoft) | `https://example.com/v1/auth/microsoft/callback` | `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET` | personal accounts only |
| [Modrinth](#modrinth) | `https://example.com/v1/auth/modrinth/callback` | `MODRINTH_CLIENT_ID`, `MODRINTH_CLIENT_SECRET` | yes |
| [Steam](#steam) | none | `STEAM_API_KEY` | no |

**Where to put the values**

- Dokploy: the **Environment** tab of the `app` stack, then **Deploy**.
- Docker Compose: `deploy/docker/.env`, then `deploy/docker/up.sh`.
- k3s: Infisical, then `deploy/cluster/secrets.sh`.

A secret is a password. Never put it in a repository, an issue or a chat; if it got out, make a new one at
the provider and delete the old.

## GitHub

1. Open [Settings, Developer settings, OAuth Apps](https://github.com/settings/developers) and choose
   **New OAuth App**. For an organization, use the same page in the organization's settings. An OAuth App,
   not a GitHub App.
2. **Application name**: what people see when they sign in, such as `ModKitsu`.
   **Homepage URL**: `https://example.com`.
   **Authorization callback URL**: `https://example.com/v1/auth/github/callback`.
   Leave "Enable Device Flow" off.
3. **Register application**. The **Client ID** is on the page: `GITHUB_CLIENT_ID`.
4. **Generate a new client secret** and copy it at once, as it is shown only now: `GITHUB_CLIENT_SECRET`.

There are no permissions to choose here: ModKitsu asks each person for "Email addresses (read-only)".

## Discord

1. Open the [developer portal](https://discord.com/developers/applications) and choose **New Application**.
2. In **OAuth2**, under **Redirects**, add `https://example.com/v1/auth/discord/callback` and save.
3. On the same page copy the **Client ID**: `DISCORD_CLIENT_ID`.
4. **Reset Secret** shows the secret once: `DISCORD_CLIENT_SECRET`.

No bot, no scopes and no installation link are needed: ModKitsu asks for `identify` and `email`.

## Google

1. In the [Google Cloud console](https://console.cloud.google.com/) make a project, then open
   [Google Auth Platform](https://console.cloud.google.com/auth/overview) and **Get started**: a name, a
   support address, audience **External**.
2. In **Branding** enter `https://example.com`, `https://example.com/legal/privacy`,
   `https://example.com/legal/terms` and the authorized domain `example.com`.
3. In **Data access**, add the scopes `openid` and `.../auth/userinfo.email`. Neither is sensitive.
4. In **Clients** choose **Create client**, type **Web application**. Under **Authorized redirect URIs**
   enter `https://example.com/v1/auth/google/callback`. "JavaScript origins" stays empty.
5. Copy the **Client ID** and the **Client secret**: `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`.
6. In **Audience** choose **Publish app**. Until then only the test users you list there can sign in.

## GitLab

1. Open [User settings, Applications](https://gitlab.com/-/user_settings/applications) and choose
   **Add new application**. For a group, use the same page in the group's settings.
2. **Name**: `ModKitsu`. **Redirect URI**: `https://example.com/v1/auth/gitlab/callback`. Keep **Confidential** ticked. Of the
   **Scopes** tick only `read_user`.
3. **Save application**. **Application ID** is `GITLAB_CLIENT_ID`, **Secret** is `GITLAB_CLIENT_SECRET`.

## Microsoft

1. In the [Entra admin center](https://entra.microsoft.com/) open **App registrations** and choose
   **New registration**.
2. **Supported account types**: the one that includes **any organizational directory and personal
   Microsoft accounts**. With another one, players cannot use their Minecraft account's Microsoft login.
3. **Redirect URI**: platform **Web**, `https://example.com/v1/auth/microsoft/callback`. **Register**.
4. **Application (client) ID** on the overview is `MICROSOFT_CLIENT_ID`.
5. In **Certificates & secrets** choose **New client secret** and copy its **Value**, not its "Secret ID":
   `MICROSOFT_CLIENT_SECRET`.
6. Note the day it expires, 24 months away at the most. From then on nobody can sign in with Microsoft
   until you make a new one.

The administrator of a company or school can write any address into its accounts, so ModKitsu takes the
address of personal accounts only.

## Modrinth

Besides signing in, this lets people [copy the projects they own there](#copying-projects-from-modrinth).

1. Open [Settings, Applications](https://modrinth.com/settings/applications) and choose **New application**.
2. **Name**: `ModKitsu`. **Scopes**: tick reading your user data (`USER_READ`) and your email address
   (`USER_READ_EMAIL`), nothing else. ModKitsu asks for exactly these two, and Modrinth refuses the
   sign-in when one is missing here.
3. **Redirect URIs**: `https://example.com/v1/auth/modrinth/callback`. Create the application.
4. The **client ID** is `MODRINTH_CLIENT_ID`. The **client secret** is shown only now:
   `MODRINTH_CLIENT_SECRET`.

## Steam

1. Open [steamcommunity.com/dev/apikey](https://steamcommunity.com/dev/apikey). Steam gives keys only to
   accounts that have spent some money there and use Steam Guard.
2. **Domain name**: `example.com`. The key is `STEAM_API_KEY`.

Steam needs no callback URL and tells nobody an email address.

## Copying projects from Modrinth

Offered as soon as Modrinth is set up. Somebody links their Modrinth account in Settings, Accounts, or signs
in with it, and then finds **Copy from Modrinth** on the dashboard. ModKitsu compares the account Modrinth
confirmed with the owner of each project and offers only what is theirs, also through an organization.

- Copied are the texts, pictures, categories, and the 50 newest versions with their files. The copy is a
  draft. Submitted versions are published once the scan finds nothing, without a review; a moderator
  sees them only if it does, or if somebody added a file of their own.
- Not copied are downloads, followers, the team, links, shaders, and later changes.
- A version is left out when ModKitsu knows none of its Minecraft versions or loaders. Add them first, as
  an administrator, in Administration, Tags.
- The files are fetched by your server and stored in your bucket: a project of 50 versions of 5 MB takes
  250 MB.

## Email

Notifications by email need a mail server that sends for you. Any that speaks SMTP with TLS will do,
except one on a private network, which Novu refuses:

| | `SMTP_HOST` | `SMTP_PORT` | `SMTP_USER` | `SMTP_PASSWORD` |
| --- | --- | --- | --- | --- |
| [Resend](https://resend.com/docs/send-with-smtp) | `smtp.resend.com` | `587` | `resend` | an API key |
| [Brevo](https://developers.brevo.com/docs/smtp-integration) | `smtp-relay.brevo.com` | `587` | the login on its SMTP page | an SMTP key, not an API key |
| Gmail, to try it out | `smtp.gmail.com` | `587` | your address | an [app password](https://myaccount.google.com/apppasswords) |

1. Add your domain at the service and make the DNS records it shows (SPF and DKIM). Without them your
   mail lands in spam or is refused.
2. Set the four variables and `SMTP_FROM`, an address of that domain such as `no-reply@example.com`. With
   Gmail it must be your own address.
3. Start Novu and deploy the app again: [deploy/docker](../deploy/docker/README.md#email).

What is stored: the address that the provider says is confirmed, renewed with each sign-in. With several
linked providers the first of the table above counts. It is shown to nobody else, never used to
find an account, and removed when the provider is unlinked or the account deleted.

## When it does not work

| What you see | Why |
| --- | --- |
| The provider says `redirect_uri` is wrong | The callback URL differs: `https`, no slash at the end, the right domain |
| "did not confirm who you are" after coming back | Wrong or expired secret. `docker logs` of `identity` says `sign-in failed` with the reason |
| A provider is missing on the sign-in page | Its ID is empty, or the app was not deployed again |
| Google: "Access blocked" | The app is still in testing: step 6 |
| No email | `docker logs` of `notification`: `novu is ready` must be there. Sign in once more, then look at Settings, Notifications for the address |
