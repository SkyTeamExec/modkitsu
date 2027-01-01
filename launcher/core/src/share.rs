//! An instance as ModKitsu keeps it, to copy it with a short code or to have it on another computer: the
//! versions of its projects and its settings, never its files.

use std::fs;

use serde::{Deserialize, Serialize};

use crate::{
    Result,
    content::{Kind, Sites, Source, Wanted},
    download::Progress,
    instance::{Instance, Instances},
    loader::Loader,
};

/// What a copy remembers of where it came from.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Link {
    pub id: String,
    pub code: String,
    pub revision: u32,
    /// Shared by the one who is signed in, so that it is theirs to change.
    pub mine: bool,
    /// The files that came with it: only those go away when it no longer has them.
    #[serde(default)]
    pub files: Vec<(Kind, String)>,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Item {
    pub kind: Kind,
    pub source: Source,
    pub project: String,
    pub release: String,
    pub title: String,
    pub on: bool,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Contents {
    pub name: String,
    pub game: String,
    pub loader: Loader,
    pub options: String,
    pub items: Vec<Item>,
    /// Files that no site has: named, not carried.
    pub missing: Vec<String>,
}

/// As the site lists and answers it.
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Entry {
    pub id: String,
    pub code: String,
    pub name: String,
    pub game: String,
    pub loader: Loader,
    pub revision: u32,
}

impl Instances {
    pub fn gather(&self, id: &str) -> Result<Contents> {
        let instance = self.look(id)?;
        let (mut items, mut missing) = (Vec::new(), Vec::new());
        for item in &instance.items {
            match (item.source, &item.project, &item.release) {
                (Some(source), Some(project), Some(release)) => items.push(Item {
                    kind: item.kind,
                    source,
                    project: project.clone(),
                    release: release.clone(),
                    title: item.title.chars().take(200).collect(),
                    on: item.on,
                }),
                _ => missing.push(item.file.chars().take(200).collect()),
            }
        }
        Ok(Contents {
            name: instance.name,
            game: instance.game,
            loader: instance.loader,
            // Absent until the game ran once.
            options: fs::read_to_string(self.game(id)?.join("options.txt")).unwrap_or_default(),
            items,
            missing,
        })
    }

    /// Makes an instance of what is shared, or brings one that was made of it up to date.
    pub async fn adopt(
        &self,
        sites: &Sites,
        what: &Contents,
        mut link: Link,
        into: Option<&str>,
        progress: &Progress,
    ) -> Result<Instance> {
        let instance = match into {
            Some(id) => self.look(id)?,
            None => self.create(Instance {
                name: what.name.clone(),
                game: what.game.clone(),
                loader: what.loader,
                ..Instance::default()
            })?,
        };
        let id = instance.id.clone();
        if instance.game != what.game || instance.loader != what.loader {
            self.restore_point(&id)?;
            self.move_to(&id, what.game.clone(), what.loader, None)?;
        }
        let before = instance.share.clone().map(|s| s.files).unwrap_or_default();
        let same = |item: &Item, mine: &crate::instance::Item| {
            mine.source == Some(item.source) && mine.project.as_deref() == Some(&item.project)
        };
        // Gone from what is shared: only what came with it.
        for mine in &instance.items {
            if before.contains(&(mine.kind, mine.file.clone())) && !what.items.iter().any(|i| same(i, mine)) {
                self.remove(&id, mine.kind, &mine.file)?;
            }
        }
        let mut wanted = Vec::new();
        for item in &what.items {
            let there = instance
                .items
                .iter()
                .any(|m| same(item, m) && m.release.as_deref() == Some(&item.release));
            if there {
                continue;
            }
            progress.at("Looking for the files");
            let (release, project) = futures_util::future::try_join(
                sites.release(item.source, &item.release),
                sites.project(item.source, &item.project),
            )
            .await?;
            wanted.push(Wanted {
                kind: item.kind,
                title: project.title,
                icon: project.icon,
                marks: project.marks,
                release,
            });
        }
        if !wanted.is_empty() {
            self.add(&sites.client, &id, wanted, progress).await?;
        }
        link.files.clear();
        for mine in self.look(&id)?.items {
            if let Some(item) = what.items.iter().find(|i| same(i, &mine)) {
                if mine.on != item.on {
                    self.switch(&id, mine.kind, &mine.file, item.on)?;
                }
                link.files.push((mine.kind, mine.file));
            }
        }
        // Settings are taken once; after that they are the person's, unless it is their own instance elsewhere.
        if !what.options.is_empty() && (into.is_none() || link.mine) {
            crate::write(&self.game(&id)?.join("options.txt"), what.options.as_bytes())?;
        }
        let mut instance = self.look(&id)?;
        instance.share = Some(link);
        self.save(&instance)?;
        Ok(instance)
    }
}
