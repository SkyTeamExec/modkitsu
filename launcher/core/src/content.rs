//! Mods, resource packs and shaders of ModKitsu, Modrinth and CurseForge. Only our own site is asked: it
//! reads the others and says everything in one form.

use std::{
    collections::{HashMap, HashSet},
    fs,
    path::PathBuf,
};

use futures_util::{StreamExt, TryStreamExt, stream};
use reqwest::{Client, StatusCode, Url};
use serde::{Deserialize, Serialize, de::DeserializeOwned};
use serde_json::{Value, json};

use crate::{
    Error, Result,
    download::Sum,
    instance::{Instance, Item},
    said,
};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Source {
    ModKitsu,
    Modrinth,
    CurseForge,
}

impl Source {
    pub(crate) fn name(self) -> &'static str {
        match self {
            Self::ModKitsu => "modkitsu",
            Self::Modrinth => "modrinth",
            Self::CurseForge => "curseforge",
        }
    }
    fn of(name: &str) -> Option<Self> {
        [Self::ModKitsu, Self::Modrinth, Self::CurseForge]
            .into_iter()
            .find(|s| s.name() == name)
    }
}

/// Whether two projects are one: they share a mark that the site gave them.
pub fn same(a: &[String], b: &[String]) -> bool {
    a.iter().any(|mark| b.contains(mark))
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Kind {
    Mod,
    ResourcePack,
    Shader,
    Modpack,
    /// These two are not for an instance: a server runs one, a world holds the other.
    Plugin,
    DataPack,
}

impl Kind {
    pub const IN_INSTANCES: [Self; 3] = [Self::Mod, Self::ResourcePack, Self::Shader];

    fn name(self) -> &'static str {
        match self {
            Self::Mod => "mod",
            Self::ResourcePack => "resourcepack",
            Self::Shader => "shader",
            Self::Modpack => "modpack",
            Self::Plugin => "plugin",
            Self::DataPack => "datapack",
        }
    }
    fn of(name: &str) -> Option<Self> {
        [
            Self::Mod,
            Self::ResourcePack,
            Self::Shader,
            Self::Modpack,
            Self::Plugin,
            Self::DataPack,
        ]
        .into_iter()
        .find(|k| k.name() == name)
    }
    /// Where the game looks for them.
    pub fn folder(self) -> &'static str {
        match self {
            Self::Mod => "mods",
            Self::ResourcePack => "resourcepacks",
            Self::Shader => "shaderpacks",
            Self::Modpack | Self::Plugin | Self::DataPack => "",
        }
    }
}

#[derive(Clone, Debug, Default, Deserialize)]
#[serde(default)]
pub struct Query {
    pub words: String,
    /// Nothing means all.
    pub source: Option<Source>,
    /// Nothing means every kind.
    pub kind: Option<Kind>,
    pub game: Option<String>,
    pub loaders: Vec<String>,
    pub categories: Vec<String>,
    pub sort: Sort,
    /// Counted from 1.
    pub page: u32,
    /// Where the page before ended, for an order all sites share.
    pub after: String,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Sort {
    #[default]
    Relevance,
    Downloads,
    Updated,
}

/// Where a project is.
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct At {
    pub source: Source,
    pub id: String,
}

#[derive(Clone, Debug, Serialize)]
pub struct Project {
    pub source: Source,
    pub id: String,
    pub slug: String,
    pub kind: Option<Kind>,
    pub title: String,
    pub summary: String,
    /// The address of a picture, or empty.
    pub icon: String,
    pub downloads: u64,
    pub updated: String,
    /// HTML that our site made safe, only of a single one.
    pub html: String,
    pub authors: Vec<String>,
    pub categories: Vec<String>,
    pub followers: u64,
    pub loaders: Vec<String>,
    pub about: Details,
    /// Where to read about it.
    pub page: String,
    pub marks: Vec<String>,
    /// Everywhere it is, itself first.
    pub sources: Vec<At>,
}

/// What is only known of a single project, and only as far as its site says it.
#[derive(Clone, Debug, Default, Serialize)]
pub struct Details {
    pub games: Vec<String>,
    pub published: String,
    pub license: String,
    pub license_url: String,
    pub client: String,
    pub server: String,
    pub links: HashMap<String, String>,
    pub gallery: Vec<Picture>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Picture {
    pub url: String,
    pub title: String,
    pub description: String,
}

/// What the pages of our site add to a project.
#[derive(Default, Deserialize)]
#[serde(default)]
struct Told {
    html: String,
    gallery: Vec<Picture>,
    authors: Vec<String>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Tag {
    pub kind: String,
    pub id: String,
    pub name: String,
    /// A drawing (SVG) that the site rebuilt from plain shapes.
    pub icon: String,
    /// What it stands under, if not simply under its kind.
    pub heading: String,
    /// The kinds of projects it is for.
    pub types: Vec<String>,
}

#[derive(Clone, Debug, Serialize)]
pub struct Found {
    pub items: Vec<Project>,
    pub more: bool,
    /// What `after` is for the next page.
    pub next: String,
    /// Sites that did not answer.
    pub away: Vec<Source>,
}

#[derive(Clone, Debug, Serialize)]
pub struct Dependency {
    pub project: String,
    pub version: Option<String>,
    pub required: bool,
    pub incompatible: bool,
}

#[derive(Clone, Debug, Serialize)]
pub struct Release {
    pub source: Source,
    pub id: String,
    pub project: String,
    pub number: String,
    /// `release`, `beta` or `alpha`.
    pub channel: String,
    pub published: String,
    pub changelog: String,
    pub games: Vec<String>,
    pub loaders: Vec<String>,
    pub needs: Vec<Dependency>,
    #[serde(skip)]
    pub file: Remote,
}

#[derive(Clone, Debug, Default)]
pub struct Remote {
    /// Empty if its author lets nobody else hand it out.
    pub url: String,
    pub name: String,
    pub size: u64,
    /// CurseForge does not know this one; it is filled in once the file is here.
    pub sha512: String,
    pub sha1: String,
}

impl Remote {
    pub fn sum(&self) -> Option<Sum> {
        Some(if self.sha512.is_empty() {
            Sum::Sha1(self.sha1.clone())
        } else {
            Sum::Sha512(self.sha512.clone())
        })
    }
}

/// A release that shall come into an instance.
#[derive(Clone, Debug)]
pub struct Wanted {
    pub kind: Kind,
    pub title: String,
    pub icon: String,
    pub marks: Vec<String>,
    pub release: Release,
}

#[derive(Clone, Debug, Serialize)]
pub struct Update {
    /// The name of the file it replaces.
    pub file: String,
    pub release: Release,
}

fn text(value: &Value, name: &str) -> String {
    value[name].as_str().unwrap_or_default().to_owned()
}
fn texts(value: &Value) -> Vec<String> {
    let list = value.as_array().into_iter().flatten();
    list.filter_map(|v| v.as_str().map(str::to_owned)).collect()
}

#[derive(Clone)]
pub struct Sites {
    pub client: Client,
    pub modkitsu: String,
}

impl Sites {
    pub fn new(client: Client) -> Self {
        Self {
            client,
            modkitsu: "https://modkitsu.com".into(),
        }
    }

    fn url(&self, source: Source, path: &[&str]) -> Result<Url> {
        let base = match source {
            Source::ModKitsu => format!("{}/v1", self.modkitsu),
            other => format!("{}/v1/content/{}", self.modkitsu, other.name()),
        };
        self.address(&base, path)
    }
    fn address(&self, base: &str, path: &[&str]) -> Result<Url> {
        let mut url = Url::parse(base).map_err(|e| Error::Said(e.to_string()))?;
        if let Ok(mut parts) = url.path_segments_mut() {
            // Each is one part, whatever is in it.
            parts.extend(path);
        }
        Ok(url)
    }

    async fn get<T: DeserializeOwned>(&self, url: Url) -> Result<T> {
        let answer = self
            .client
            .get(url)
            .timeout(std::time::Duration::from_secs(20))
            .send()
            .await?;
        if answer.status() == StatusCode::NOT_FOUND {
            return said("It is no longer there.");
        }
        if answer.status() == StatusCode::UNPROCESSABLE_ENTITY {
            return said("ModKitsu cannot search for this yet. Choose another type.");
        }
        if answer.status() == StatusCode::BAD_GATEWAY {
            return said("The site it comes from does not answer right now. Try again in a while.");
        }
        Ok(answer.error_for_status()?.json().await?)
    }

    async fn post(&self, url: Url, body: &Value) -> Result<Value> {
        Ok(self
            .client
            .post(url)
            .json(body)
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?)
    }

    pub async fn search(&self, query: &Query) -> Result<Found> {
        let mut url = self.address(&self.modkitsu, &["v1", "content", "search"])?;
        {
            let mut pairs = url.query_pairs_mut();
            if let Some(kind) = query.kind {
                pairs.append_pair("type", kind.name());
            }
            pairs
                .append_pair("page", &query.page.clamp(1, 50).to_string())
                .append_pair("q", query.words.trim())
                .append_pair(
                    "sort",
                    match query.sort {
                        Sort::Relevance => "relevance",
                        Sort::Downloads => "downloads",
                        Sort::Updated => "updated",
                    },
                );
            if query.sort != Sort::Relevance {
                pairs.append_pair("after", &query.after);
            }
            if let Some(source) = query.source {
                pairs.append_pair("source", source.name());
            }
            if let Some(game) = &query.game {
                pairs.append_pair("game_version", game);
            }
            for category in &query.categories {
                pairs.append_pair("category", category);
            }
            for loader in &query.loaders {
                pairs.append_pair("loader", loader);
            }
        }
        let answer: Value = self.get(url).await?;
        let items = answer["items"].as_array().into_iter().flatten();
        Ok(Found {
            items: items
                .filter_map(|v| {
                    let first = Source::of(v["sources"][0]["source"].as_str()?)?;
                    Some(self.read_project(first, v))
                })
                .collect(),
            more: answer["more"] == true,
            next: text(&answer, "next"),
            away: texts(&answer["away"])
                .iter()
                .filter_map(|s| Source::of(s))
                .collect(),
        })
    }

    fn read_project(&self, source: Source, v: &Value) -> Project {
        let (id, slug) = (text(v, "id"), text(v, "slug"));
        let (mut icon, mut page, mut marks) = (text(v, "icon"), text(v, "page"), texts(&v["marks"]));
        if source == Source::ModKitsu {
            if !icon.is_empty() {
                icon = format!("{}/launcher/icon/{icon}", self.modkitsu);
            }
            page = format!("{}/projects/{slug}", self.modkitsu);
            if marks.is_empty() {
                // As the site marks them: a slug is the same project's here and at Modrinth.
                marks.push(format!("modrinth/{slug}"));
            }
        }
        let mut sources: Vec<At> = v["sources"]
            .as_array()
            .into_iter()
            .flatten()
            .filter_map(|at| {
                Some(At {
                    source: Source::of(at["source"].as_str()?)?,
                    id: text(at, "id"),
                })
            })
            .collect();
        if sources.is_empty() {
            sources.push(At {
                source,
                id: id.clone(),
            });
        }
        Project {
            kind: Kind::of(v["type"].as_str().unwrap_or_default()),
            title: text(v, "title"),
            summary: text(v, "summary"),
            downloads: v["downloads"].as_u64().unwrap_or_default(),
            updated: text(v, "updated_at"),
            html: String::new(),
            authors: if source == Source::ModKitsu {
                vec![]
            } else {
                texts(&v["authors"])
            },
            categories: texts(&v["categories"]),
            followers: v["followers"].as_u64().unwrap_or_default(),
            loaders: texts(&v["loaders"]),
            about: Details {
                games: texts(&v["game_versions"]),
                published: text(
                    v,
                    if source == Source::ModKitsu {
                        "created_at"
                    } else {
                        "published_at"
                    },
                ),
                license: text(v, "license"),
                license_url: text(v, "license_url"),
                client: text(v, "client_side"),
                server: text(v, "server_side"),
                links: HashMap::deserialize(&v["links"]).unwrap_or_default(),
                // Of ours these are hashes; `told` has their addresses.
                gallery: Vec::deserialize(&v["gallery"]).unwrap_or_default(),
            },
            source,
            id,
            slug,
            icon,
            page,
            marks,
            sources,
        }
    }

    /// What projects can be filtered by: categories and versions of Minecraft.
    pub async fn tags(&self) -> Result<Vec<Tag>> {
        #[derive(Deserialize)]
        struct All {
            items: Vec<Tag>,
        }
        let all: All = self.get(self.address(&self.modkitsu, &["v1", "tags"])?).await?;
        Ok(all.items)
    }

    pub async fn project(&self, source: Source, id: &str) -> Result<Project> {
        let value: Value = self.get(self.url(source, &["projects", id])?).await?;
        Ok(self.read_project(source, &value))
    }

    /// The same with its text and pictures, for a page about it.
    pub async fn whole_project(&self, source: Source, id: &str) -> Result<Project> {
        let path = ["launcher", "about", source.name(), id];
        let (project, told) = tokio::join!(
            self.project(source, id),
            self.get::<Told>(self.address(&self.modkitsu, &path)?)
        );
        // It is worth showing without this too.
        let (mut project, told) = (project?, told.unwrap_or_default());
        project.html = told.html;
        if source == Source::ModKitsu {
            project.about.gallery = told.gallery;
            project.authors = told.authors;
        }
        Ok(project)
    }

    fn read_release(&self, source: Source, v: &Value) -> Option<Release> {
        let files = v["files"].as_array()?;
        let file = files.iter().find(|f| f["is_primary"] == true).or(files.first())?;
        let id = text(v, "id");
        let hex = |name: &str, long: usize| {
            let sum = text(file, name);
            let right = sum.len() == long && sum.bytes().all(|b| b.is_ascii_hexdigit());
            if right { sum } else { String::new() }
        };
        let (sha512, sha1) = (hex("sha512", 128), hex("sha1", 40));
        // Nothing comes into an instance without a sum to compare it with.
        if sha512.is_empty() && sha1.is_empty() {
            return None;
        }
        let url = if source == Source::ModKitsu {
            format!("{}/v1/versions/{id}/download?sha512={sha512}", self.modkitsu)
        } else {
            text(file, "url")
        };
        let needs = v["dependencies"]
            .as_array()
            .into_iter()
            .flatten()
            .filter_map(|d| {
                Some(Dependency {
                    project: d["project_id"].as_str()?.to_owned(),
                    version: d["version_id"].as_str().map(str::to_owned),
                    required: d["kind"] == "required",
                    incompatible: d["kind"] == "incompatible",
                })
            });
        Some(Release {
            source,
            project: text(v, "project_id"),
            number: text(v, "version_number"),
            channel: text(v, "channel"),
            published: text(v, "published_at"),
            changelog: text(v, "changelog_md"),
            games: texts(&v["game_versions"]),
            loaders: texts(&v["loaders"]),
            needs: needs.collect(),
            file: Remote {
                url,
                name: text(file, "filename"),
                size: file["size_bytes"].as_u64().unwrap_or_default(),
                sha512,
                sha1,
            },
            id,
        })
    }

    pub async fn release(&self, source: Source, id: &str) -> Result<Release> {
        let value: Value = self.get(self.url(source, &["versions", id])?).await?;
        self.read_release(source, &value)
            .map_or_else(|| said("This version has no file."), Ok)
    }

    /// The releases of a project, newest first; of other sites, only those for `game` if it is named.
    pub async fn releases(&self, source: Source, project: &str, game: Option<&str>) -> Result<Vec<Release>> {
        let (mut all, mut cursor) = (Vec::new(), None::<String>);
        // shortcut: the newest 1000, ask the server for those that fit once projects have more
        for _ in 0..10 {
            let mut url = self.url(source, &["projects", project, "versions"])?;
            if source == Source::ModKitsu {
                url.query_pairs_mut().append_pair("limit", "100");
            } else if let Some(game) = game {
                url.query_pairs_mut().append_pair("game_version", game);
            }
            if let Some(cursor) = &cursor {
                url.query_pairs_mut().append_pair("cursor", cursor);
            }
            let page: Value = self.get(url).await?;
            let items = page["items"].as_array().into_iter().flatten();
            all.extend(
                items
                    .filter(|v| v["status"] == "published")
                    .filter_map(|v| self.read_release(source, v)),
            );
            cursor = page["next_cursor"].as_str().map(str::to_owned);
            if cursor.is_none() {
                break;
            }
        }
        Ok(all)
    }

    /// The newest release that runs in the instance: a finished one, or else a beta.
    async fn best(
        &self,
        source: Source,
        project: &str,
        kind: Kind,
        instance: &Instance,
    ) -> Result<Option<Release>> {
        let mut releases = self.releases(source, project, Some(&instance.game)).await?;
        releases.retain(|r| fits(r, kind, instance));
        // Quilt runs mods for Fabric too, but its own come first.
        let own = instance.loader.name();
        releases.sort_by_key(|r| {
            (
                r.channel != "release",
                kind == Kind::Mod && !r.loaders.iter().any(|l| l == own),
            )
        });
        Ok(releases.into_iter().next())
    }

    /// A release and everything it needs that is not in the instance yet. Without a release, the best one.
    pub async fn plan(
        &self,
        source: Source,
        project: &str,
        release: Option<&str>,
        instance: &Instance,
    ) -> Result<Vec<Wanted>> {
        let mut all: Vec<Wanted> = Vec::new();
        let have = |id: &str| instance.items.iter().any(|i| i.project.as_deref() == Some(id));
        let mut seen = HashSet::new();
        let mut open = vec![(project.to_owned(), release.map(str::to_owned), None::<String>)];
        while let Some((id, version, needed_by)) = open.pop() {
            let about = self.project(source, &id).await?;
            let there = |i: &Item| i.is(source, &about.id, &about.marks);
            if !seen.insert(about.id.clone()) || (needed_by.is_some() && instance.items.iter().any(there)) {
                continue;
            }
            let kind = about.kind.unwrap_or(Kind::Mod);
            if kind == Kind::Modpack {
                return said("A modpack becomes an instance of its own.");
            }
            if !Kind::IN_INSTANCES.contains(&kind) {
                return said(format!(
                    "{} does not go into an instance. Download its file instead.",
                    about.title
                ));
            }
            let release = match version {
                Some(version) => Some(self.release(source, &version).await?),
                None => self.best(source, &about.id, kind, instance).await?,
            };
            // A dependency may name a build for another loader.
            let release = match release {
                Some(r) if needed_by.is_some() && !fits(&r, kind, instance) => {
                    self.best(source, &about.id, kind, instance).await?
                }
                other => other,
            };
            let why = needed_by
                .map(|n| format!(", which {n} needs,"))
                .unwrap_or_default();
            let Some(release) = release else {
                return said(format!(
                    "{}{why} has no version for {}.",
                    about.title,
                    instance.what()
                ));
            };
            if release.project != about.id {
                return said("This version belongs to another project.");
            }
            if release.file.url.is_empty() {
                return said(format!(
                    "The author of {}{why} lets only {} hand it out. Download it on its page there, then add it with “From a file”.",
                    about.title,
                    if source == Source::CurseForge {
                        "CurseForge"
                    } else {
                        "its site"
                    },
                ));
            }
            if let Some(foe) = release
                .needs
                .iter()
                .find(|d| d.incompatible && d.version.is_none() && have(&d.project))
            {
                let known = instance
                    .items
                    .iter()
                    .find(|i| i.project.as_deref() == Some(&foe.project));
                let foe = known.map(|i| i.title.as_str()).unwrap_or_default();
                return said(format!(
                    "{} does not work together with {foe}. Remove that first.",
                    about.title
                ));
            }
            for need in release.needs.iter().filter(|d| d.required) {
                open.push((
                    need.project.clone(),
                    need.version.clone(),
                    Some(about.title.clone()),
                ));
            }
            all.push(Wanted {
                kind,
                title: about.title,
                icon: about.icon,
                marks: about.marks,
                release,
            });
        }
        Ok(all)
    }

    /// Newer releases of what is in the instance.
    pub async fn updates(&self, instance: &Instance) -> Result<Vec<Update>> {
        let known: Vec<&Item> = instance
            .items
            .iter()
            .filter(|i| i.project.is_some() && !i.pinned)
            .collect();
        let mut updates = Vec::new();
        // One question for everything of other sites.
        let others: Vec<Value> = known
            .iter()
            .filter_map(|i| {
                let source = i.source.filter(|s| *s != Source::ModKitsu)?;
                Some(json!({"source": source.name(), "type": i.kind.name(), "project_id": i.project, "sha512": i.sha512}))
            })
            .collect();
        if !others.is_empty() {
            let body = json!({"game_version": instance.game, "loaders": instance.loader.runs(&instance.game), "items": others});
            let answer = self
                .post(
                    self.address(&self.modkitsu, &["v1", "content", "updates"])?,
                    &body,
                )
                .await?;
            for new in answer["items"].as_array().into_iter().flatten() {
                let Some(source) = Source::of(new["source"].as_str().unwrap_or_default()) else {
                    continue;
                };
                let Some(release) = self.read_release(source, &new["version"]) else {
                    continue;
                };
                let item = known
                    .iter()
                    .find(|i| i.source == Some(source) && i.project.as_deref() == Some(&release.project));
                updates.extend(item.map(|i| (*i, release)));
            }
        }
        let of = |source| known.iter().copied().filter(move |i| i.source == Some(source));
        let own = of(Source::ModKitsu).map(|item| async move {
            let project = item.project.as_deref().unwrap_or_default();
            let best = self.best(Source::ModKitsu, project, item.kind, instance).await?;
            Ok::<_, Error>(best.map(|release| (item, release)))
        });
        let own: Vec<_> = stream::iter(own.collect::<Vec<_>>())
            .buffer_unordered(8)
            .try_collect()
            .await?;
        updates.extend(own.into_iter().flatten());
        Ok(updates
            .into_iter()
            // A version chosen by hand may be newer than the newest finished one.
            .filter(|(item, r)| {
                item.release.as_ref() != Some(&r.id)
                    && r.file.sha512 != item.sha512
                    && r.published > item.published
            })
            .map(|(item, release)| Update {
                file: item.file.clone(),
                release,
            })
            .collect())
    }

    /// What files are, by their SHA-512; none needs to have the name that its site gave it.
    pub async fn identify(&self, files: &[(String, PathBuf)]) -> Result<HashMap<String, Wanted>> {
        let mut found = HashMap::new();
        let read = |sha: String, about: Project, release: Release| {
            // The main file of the release is not always the one that was asked for.
            let kind = about
                .kind
                .filter(|k| Kind::IN_INSTANCES.contains(k) && sha == release.file.sha512)?;
            Some((
                sha,
                Wanted {
                    kind,
                    title: about.title,
                    icon: about.icon,
                    marks: about.marks,
                    release,
                },
            ))
        };
        for some in files.chunks(100) {
            let sums: Vec<&String> = some.iter().map(|(sum, _)| sum).collect();
            // Of one that is gone by now nobody needs to know what it is.
            let prints: HashMap<&String, u32> = some
                .iter()
                .filter_map(|(sum, path)| Some((sum, fingerprint(&fs::read(path).ok()?))))
                .collect();
            let body = json!({"sha512s": sums});
            let with_prints = json!({"sha512s": sums, "fingerprints": prints});
            let ours = self.post(self.url(Source::ModKitsu, &["files", "lookup"])?, &body);
            let theirs = self.post(
                self.address(&self.modkitsu, &["v1", "content", "lookup"])?,
                &with_prints,
            );
            // Either may fail; then its files are just files.
            let (ours, theirs) = futures_util::future::join(ours, theirs).await;
            for known in theirs.unwrap_or_default()["items"]
                .as_array()
                .into_iter()
                .flatten()
            {
                let Some(source) = Source::of(&text(known, "source")) else {
                    continue;
                };
                let sha = text(known, "sha512");
                let about = self.read_project(source, &known["project"]);
                let Some(mut release) = self.read_release(source, &known["version"]) else {
                    continue;
                };
                // CurseForge names no SHA-512, and its fingerprint is short: only the same SHA-1 is proof.
                if release.file.sha512.is_empty()
                    && let Some((_, path)) = some.iter().find(|(sum, _)| *sum == sha)
                    && crate::pack::sha1(path).is_ok_and(|s| s == release.file.sha1)
                {
                    release.file.sha512.clone_from(&sha);
                }
                found.extend(read(sha, about, release));
            }
            let ours = ours.unwrap_or_default();
            let asked = ours["items"]
                .as_array()
                .into_iter()
                .flatten()
                .map(|m| async move {
                    let source = Source::ModKitsu;
                    let release = self.release(source, m["version_id"].as_str()?).await.ok()?;
                    let about = self.project(source, &release.project).await.ok()?;
                    Some((text(m, "sha512"), about, release))
                });
            // Ours come last, so they win.
            let asked: Vec<_> = stream::iter(asked.collect::<Vec<_>>())
                .buffer_unordered(8)
                .collect()
                .await;
            found.extend(
                asked
                    .into_iter()
                    .flatten()
                    .filter_map(|(sha, about, r)| read(sha, about, r)),
            );
        }
        Ok(found)
    }
}

/// How CurseForge names a file: `MurmurHash2` with seed 1 of all but its white space. As in agent/host/sums.go.
fn fingerprint(file: &[u8]) -> u32 {
    const MUL: u32 = 0x5bd1_e995;
    let solid = || file.iter().filter(|b| !matches!(b, 9 | 10 | 13 | 32));
    #[expect(
        clippy::cast_possible_truncation,
        reason = "the sum is made with the low 32 bits"
    )]
    let mut hash = 1 ^ solid().count() as u32;
    let (mut word, mut have) = (0, 0);
    for byte in solid() {
        word |= u32::from(*byte) << (8 * have);
        have += 1;
        if have == 4 {
            let k = word.wrapping_mul(MUL);
            hash = hash.wrapping_mul(MUL) ^ (k ^ (k >> 24)).wrapping_mul(MUL);
            (word, have) = (0, 0);
        }
    }
    if have > 0 {
        hash = (hash ^ word).wrapping_mul(MUL);
    }
    hash = (hash ^ (hash >> 13)).wrapping_mul(MUL);
    hash ^ (hash >> 15)
}

/// Whether a release runs in an instance.
pub fn fits(release: &Release, kind: Kind, instance: &Instance) -> bool {
    let runs = instance.loader.runs(&instance.game);
    release.games.contains(&instance.game)
        && (kind != Kind::Mod
            || release.loaders.iter().any(|l| runs.contains(&l.as_str()))
            // Mods older than the other loaders name none.
            || (release.loaders.is_empty() && runs.contains(&"forge")))
}
