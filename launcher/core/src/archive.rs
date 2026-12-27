use std::{
    fs,
    io::{self, Read, Seek},
    path::Path,
};

use zip::ZipArchive;

use crate::{Result, inside, said};

/// More than any pack or library has: whoever goes beyond wants to fill the disk.
const MOST_BYTES: u64 = 4 << 30;
const MOST_FILES: usize = 100_000;

pub type Archive = ZipArchive<fs::File>;

pub fn open(path: &Path) -> Result<Archive> {
    Ok(ZipArchive::new(fs::File::open(path)?)?)
}

/// One file of it as bytes, up to 64 MiB.
pub fn read<R: Read + Seek>(archive: &mut ZipArchive<R>, name: &str) -> Result<Option<Vec<u8>>> {
    let entry = match archive.by_name(name) {
        Ok(entry) => entry,
        Err(zip::result::ZipError::FileNotFound) => return Ok(None),
        Err(problem) => return Err(problem.into()),
    };
    let mut bytes = Vec::new();
    entry.take((64 << 20) + 1).read_to_end(&mut bytes)?;
    if bytes.len() > 64 << 20 {
        return said(format!("“{name}” in the archive is too large."));
    }
    Ok(Some(bytes))
}

/// Unpacks the files for which `name` gives a path in `to`. Only as plain files, and never outside of it.
pub fn unpack<R: Read + Seek>(
    archive: &mut ZipArchive<R>,
    to: &Path,
    name: impl Fn(&str) -> Option<String>,
) -> Result<()> {
    if archive.len() > MOST_FILES {
        return said("The archive has too many files.");
    }
    let mut left = MOST_BYTES;
    for n in 0..archive.len() {
        let mut entry = archive.by_index(n)?;
        let Some(path) = name(&entry.name()?).filter(|_| entry.is_file()) else {
            continue;
        };
        let path = inside(to, &path)?;
        if let Some(dir) = path.parent() {
            fs::create_dir_all(dir)?;
        }
        // What it says about its size may be a lie, so what comes out counts.
        let size = io::copy(&mut (&mut entry).take(left + 1), &mut fs::File::create(path)?)?;
        if size > left {
            return said("The archive is too large once it is unpacked.");
        }
        left -= size;
    }
    Ok(())
}
