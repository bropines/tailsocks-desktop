//! What other devices share. See `go/internal/protocol/drive.go`.

use serde::{Deserialize, Serialize};

/// The last entry of a page.
#[derive(Clone, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
pub struct DriveAfter {
    pub name: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub folder: bool,
}

/// One page of a folder. The names come from other devices.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveList {
    /// The folders first. No entry is there twice.
    pub entries: Vec<DriveEntry>,
    /// There are entries after these.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub more: bool,
    /// Entries of the whole folder whose names cannot be used.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub skipped: u64,
    /// Why it is not known what is in the folder: "not_allowed" and so on, or
    /// one that only a newer layer knows. See `Drive*` in Go.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// The same in words.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

/// A device, a share, a folder or a file.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveEntry {
    pub name: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub folder: bool,
    /// Of a file, or -1 if it is not known.
    pub size: i64,
    /// Seconds since 1970, or 0 if it is not known.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub modified: i64,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Drive {
    /// The oldest first. The layer forgets them when it ends.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub downloads: Vec<DriveDownload>,
    /// The remembered folder, or empty for the one of Taildrop. Perhaps it is
    /// gone.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub folder: String,
    /// How many downloads run at once. A whole folder is one. 0 is a layer
    /// that is too old for [`super::Call::DriveSettings`].
    #[serde(default, skip_serializing_if = "is_zero")]
    pub at_once: u64,
    /// The oldest first, as `downloads`.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub uploads: Vec<DriveUpload>,
}

/// A local file or folder that goes to a share.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveUpload {
    pub id: String,
    /// Where it goes: the folder's path and its name.
    pub path: Vec<String>,
    /// The local file or folder.
    pub local: String,
    /// -1 if it is not known.
    pub size: i64,
    pub loaded: i64,
    /// Bytes per second.
    pub speed: i64,
    pub state: DownloadState,
    /// As in [`DriveList::problem`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// Only of a folder, as in [`DriveDownload::tree`].
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub tree: Option<DriveSaved>,
}

/// The answer to [`super::Call::DriveMkdir`] and [`super::Call::DriveRename`].
/// Without `problem` it worked.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveChange {
    /// As in [`DriveList::problem`], and "exists".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

/// One for each path, in the same order.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveDeleted {
    pub items: Vec<DriveDeletedItem>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveDeletedItem {
    pub path: Vec<String>,
    /// Without it, it was deleted.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

/// The beginning of a file.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveRead {
    /// Base64, standard.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub data: String,
    /// Of the whole file, -1 if it is not known.
    pub size: i64,
    /// There is more after `data`.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub more: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

/// One for each local path, in the same order.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveUploadsBegun {
    pub items: Vec<DriveUploadBegun>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveUploadBegun {
    /// Its ID, if it is in the queue.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub upload: String,
    /// Why it is not.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
}

/// A file, or a folder with `tree`, as in [`super::Call::DriveDownload`].
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveDownloadItem {
    pub path: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub tree: Option<DriveTree>,
}

/// One for each item, in the same order.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveDownloadsBegun {
    pub items: Vec<DriveDownloadBegun>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveDownloadBegun {
    /// Its ID, if it is in the queue.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub download: String,
    /// Why it is not.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum DownloadState {
    Queued,
    Loading,
    Done,
    Failed,
    Canceled,
    /// One that only a newer layer knows.
    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveDownload {
    pub id: String,
    /// The device, its share, the folders, and the file.
    pub path: Vec<String>,
    /// The folder that was chosen, or empty for the one of Taildrop.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub folder: String,
    /// -1 if it is not known.
    pub size: i64,
    pub loaded: i64,
    /// Bytes per second.
    pub speed: i64,
    pub state: DownloadState,
    /// Where the file is. The user may have moved it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub saved: String,
    /// Why it is not marked as a file from another computer.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub note: String,
    /// As in [`DriveList::problem`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// Only of a folder. Then `size` is the one that was counted, and in the
    /// end `loaded` is the size of what was saved.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub tree: Option<DriveSaved>,
}

/// It is only worth a question without `over` and `problem`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveMeasure {
    pub tree: DriveTree,
    pub limits: DriveLimits,
    /// Which limit is exceeded: "depth", "entries", "size", or another one.
    /// Then `tree` is only a part.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub over: String,
    /// As in [`DriveList::problem`]. Then `tree` says nothing.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveLimits {
    pub depth: u64,
    /// Files and folders.
    pub entries: u64,
    /// Of all files.
    pub size: i64,
}

/// What is in a folder, with all folders in it and itself.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveTree {
    pub files: u64,
    pub folders: u64,
    pub size: i64,
    /// These have a name that cannot be used, or no size.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub skipped: u64,
    /// Some of `folders`, of which it is not known what is in them.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub unlisted: u64,
}

/// How much of a folder was saved. `all_folders` is 0 until it is counted.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveSaved {
    pub all_files: u64,
    pub all_folders: u64,
    pub files: u64,
    pub folders: u64,
    /// Those of [`DriveTree`], and files that are not what was counted.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub skipped: u64,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub failed: u64,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub unlisted: u64,
}

fn is_zero(n: &u64) -> bool {
    *n == 0
}

fn is_zero_i64(n: &i64) -> bool {
    *n == 0
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_new_state_can_be_read() {
        assert_eq!(serde_json::from_str::<DownloadState>("\"paused\"").unwrap(), DownloadState::Unknown);
        assert_eq!(serde_json::from_str::<DownloadState>("\"loading\"").unwrap(), DownloadState::Loading);
    }
}
