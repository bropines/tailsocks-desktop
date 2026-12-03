package protocol

// Taildrive: the folders that other devices share with this one. Those of this
// computer are in driveshare.go.
const (
	// DriveListParams -> DriveList. It asks the other device, so it may take
	// most of a minute.
	MethodDriveList = "drive.list"
	// DriveMeasureParams -> DriveMeasure: how much is in a folder and all
	// folders in it. It changes nothing, and may take as long as a list.
	MethodDriveMeasure = "drive.measure"
	// DriveDownloadParams -> DriveDownloadID. It only puts the file into the
	// queue; what happens to it comes as events.
	MethodDriveDownload = "drive.download"
	// DriveDownloadID -> {}. If it is over, nothing happens.
	MethodDriveCancel = "drive.cancel"
	// DriveDownloadAllParams -> DriveDownloadAllResult. It puts several files
	// and folders into the queue.
	MethodDriveDownloadAll = "drive.download_all"
	// DriveSettingsParams -> {}; in any state of the account.
	MethodDriveSettings = "drive.settings"

	// They change a share of another device, which must allow that. Each
	// asks the device, so it may take most of a minute. Problems of the
	// device are in the answer, as in DriveList.

	// DriveMkdirParams -> DriveChange.
	MethodDriveMkdir = "drive.mkdir"
	// DriveRenameParams -> DriveChange. It also moves, within one share.
	MethodDriveRename = "drive.rename"
	// DriveDeleteParams -> DriveDeleted.
	MethodDriveDelete = "drive.delete"
	// DriveReadParams -> DriveRead. It changes nothing.
	MethodDriveRead = "drive.read"
	// DriveUploadParams -> DriveUploadsBegun. It only puts them into the
	// queue; what happens to them is in Drive.Uploads.
	MethodDriveUpload = "drive.upload"
	// DriveUploadID -> {}. If it is over, nothing happens.
	MethodDriveCancelUpload = "drive.cancel_upload"
)

// Limits of the calls that change shares. More is refused as bad params.
const (
	DriveMaxRead  = 4 << 20 // bytes of DriveReadParams.Limit
	DriveMaxItems = 1000    // paths of DriveDeleteParams, files of DriveUploadParams
)

// CodeDriveSave: files cannot be saved in the folder, and nothing was done.
// The user must choose another one.
const CodeDriveSave = "drive_save"

// Why a folder or a file could not be had, for a text in the user's language.
// Others may come.
const (
	DriveNotConnected = "not_connected" // the account, or its network is not known yet
	DriveNotAllowed   = "not_allowed"   // this device has no "drive:access"
	DriveDenied       = "denied"        // the other device refused it
	DriveNotFound     = "not_found"
	DriveOffline      = "offline"     // the other device
	DriveUnreachable  = "unreachable" // the other device, or its file server
	DriveTimeout      = "timeout"
	DriveTooLarge     = "too_large"  // the list of what is in the folder
	DriveBroken       = "broken"     // the connection ended too early
	DriveNotFolder    = "not_folder" // only of a list: it is a file
	DriveExists       = "exists"     // only of a change: the name is taken, and nothing was replaced
	DriveNotFile      = "not_file"   // only of a read: it is a folder
	DriveFailed       = "failed"     // only of an item of DriveDeleted: see the reason
)

// DriveListParams asks for one page of what is in a folder.
type DriveListParams struct {
	ID string `json:"id"`
	// Path is a device, its share, and the folders in it. Without any of them
	// the devices are listed. The names are those of earlier answers.
	Path []string `json:"path"`
	// After is the last entry of the page before, or missing for the first.
	After *DriveAfter `json:"after,omitempty"`
}

type DriveAfter struct {
	Name   string `json:"name"`
	Folder bool   `json:"folder,omitempty"`
}

// DriveList is one page: the folders first, then the files. The names come
// from other devices. If Problem is set, there is nothing else but Reason, and
// what is in the folder is not known.
type DriveList struct {
	Entries []DriveEntry `json:"entries"`
	More    bool         `json:"more,omitempty"` // there are entries after these
	// Skipped entries of the whole folder have names that cannot be used.
	Skipped int    `json:"skipped,omitempty"`
	Problem string `json:"problem,omitempty"` // one of Drive..., or ""
	Reason  string `json:"reason,omitempty"`  // the same in words
}

// DriveEntry is a device, a share, a folder or a file.
type DriveEntry struct {
	Name     string `json:"name"`
	Folder   bool   `json:"folder,omitempty"`
	Size     int64  `json:"size"`               // of a file, or -1 if it is not known
	Modified int64  `json:"modified,omitempty"` // seconds since 1970, or 0 if it is not known
}

// Limits that a whole folder exceeds. Others may come.
const (
	DriveOverDepth   = "depth"
	DriveOverEntries = "entries"
	DriveOverSize    = "size"
)

type DriveMeasureParams struct {
	ID   string   `json:"id"`
	Path []string `json:"path"` // the device, its share, and the folders in it
}

// DriveMeasure is only worth a question without Over and Problem.
type DriveMeasure struct {
	Tree    DriveTree   `json:"tree"`
	Limits  DriveLimits `json:"limits"`
	Over    string      `json:"over,omitempty"`    // one of DriveOver...; then Tree is only a part
	Problem string      `json:"problem,omitempty"` // as in DriveList; then Tree says nothing
	Reason  string      `json:"reason,omitempty"`  // the same in words
}

type DriveLimits struct {
	Depth   int   `json:"depth"`   // of folders in the folder
	Entries int   `json:"entries"` // files and folders
	Size    int64 `json:"size"`    // of all files
}

// DriveTree is what is in a folder, with all folders in it and itself. Nothing
// says which of it are links: the other device follows them.
type DriveTree struct {
	Files   int   `json:"files"`
	Folders int   `json:"folders"`
	Size    int64 `json:"size"` // of the files
	// Skipped entries have a name that cannot be used, or no size. They are
	// not in Files and Folders.
	Skipped int `json:"skipped,omitempty"`
	// Unlisted folders are in Folders, but what is in them is not known.
	Unlisted int `json:"unlisted,omitempty"`
}

// DriveSaved is how much of a folder was downloaded. All... is 0 until it was
// counted again at the beginning.
type DriveSaved struct {
	AllFiles   int `json:"all_files"`
	AllFolders int `json:"all_folders"`
	Files      int `json:"files"`
	Folders    int `json:"folders"`
	// Skipped are those of DriveTree, and files that are not what was counted.
	Skipped  int `json:"skipped,omitempty"`
	Failed   int `json:"failed,omitempty"` // files; Error has the first reason
	Unlisted int `json:"unlisted,omitempty"`
}

// DriveDownloadParams downloads a file, or a folder if Tree is set. It never
// replaces another one.
type DriveDownloadParams struct {
	ID   string   `json:"id"`
	Path []string `json:"path"` // the device, its share, the folders, and the file
	// Folder is the full path of a folder that exists, or "" for the account's
	// Taildrop folder.
	Folder string `json:"folder,omitempty"`
	// Tree is what a folder had when it was counted, and what the user has
	// agreed to. If there is more by now, nothing is downloaded.
	Tree *DriveTree `json:"tree,omitempty"`
}

// DriveDownloadAllParams: with CodeDriveSave nothing has begun. Otherwise
// one that is refused does not stop the others.
type DriveDownloadAllParams struct {
	ID     string              `json:"id"`
	Folder string              `json:"folder,omitempty"` // for all, as in DriveDownloadParams
	Items  []DriveDownloadItem `json:"items"`
}

// DriveDownloadItem is as in DriveDownloadParams.
type DriveDownloadItem struct {
	Path []string   `json:"path"`
	Tree *DriveTree `json:"tree,omitempty"`
}

// DriveDownloadAllResult has one item for each, in the same order.
type DriveDownloadAllResult struct {
	Items []DriveDownloadBegun `json:"items"`
}

// DriveDownloadBegun has either of them.
type DriveDownloadBegun struct {
	Download string `json:"download,omitempty"` // its ID: it is in the queue
	Error    string `json:"error,omitempty"`    // why it is not
}

// DriveSettingsParams changes only what is present.
type DriveSettingsParams struct {
	ID string `json:"id"`
	// Folder is the full path of a folder that exists and can be written to,
	// or "" for the one of Taildrop. It is only remembered: each download
	// names its own one.
	Folder *string `json:"folder,omitempty"`
	AtOnce int     `json:"at_once,omitempty"` // 1 to 4
}

type DriveDownloadID struct {
	ID       string `json:"id"` // of the account
	Download string `json:"download"`
}

// Drive has the downloads, the oldest first. They are forgotten when the
// layer ends. Then what is not complete is deleted, and it is never continued:
// the file could be another one by then.
type Drive struct {
	Downloads []DriveDownload `json:"downloads,omitempty"`
	// Folder is what DriveSettingsParams remembers, or "". Perhaps it is gone.
	Folder string `json:"folder,omitempty"`
	// AtOnce is how many downloads run at once. A whole folder is one. If it
	// is missing, the layer is too old for DriveSettingsParams.
	AtOnce int `json:"at_once,omitempty"`
	// Uploads, the oldest first, are forgotten when the layer ends like the
	// downloads. What was sent stays, except the part of a file.
	Uploads []DriveUpload `json:"uploads,omitempty"`
}

// States of a download.
const (
	DownloadQueued   = "queued"
	DownloadLoading  = "loading"
	DownloadDone     = "done"
	DownloadFailed   = "failed"   // see Problem and Error
	DownloadCanceled = "canceled" // by the user, or see Error
)

type DriveDownload struct {
	ID     string   `json:"id"`
	Path   []string `json:"path"`             // as in DriveDownloadParams
	Folder string   `json:"folder,omitempty"` // the same
	Size   int64    `json:"size"`             // -1 if it is not known
	Loaded int64    `json:"loaded"`
	Speed  int64    `json:"speed"` // bytes per second
	State  string   `json:"state"`
	// Saved is its full path; the user may have moved it. Of a folder it is
	// also there if only a part was saved.
	Saved string `json:"saved,omitempty"`
	// Note says why the file is not marked as one from another computer.
	Note    string `json:"note,omitempty"`
	Problem string `json:"problem,omitempty"` // one of Drive..., or ""
	Error   string `json:"error,omitempty"`
	// Tree is only set for a folder. Then Size is the one that was counted,
	// and in the end Loaded is the size of what was saved.
	Tree *DriveSaved `json:"tree,omitempty"`
}

// DriveMkdirParams makes a folder. Path ends with its name, after at least a
// device and its share.
type DriveMkdirParams struct {
	ID   string   `json:"id"`
	Path []string `json:"path"`
}

// DriveRenameParams gives a file or folder another name or place. To is a
// whole path on the same device and in the same share. Nothing is replaced:
// if To is taken, the answer has DriveExists.
type DriveRenameParams struct {
	ID   string   `json:"id"`
	Path []string `json:"path"`
	To   []string `json:"to"`
}

// DriveDeleteParams deletes files and folders, a folder with everything in
// it, one after another. One that fails does not stop the others.
type DriveDeleteParams struct {
	ID    string     `json:"id"`
	Paths [][]string `json:"paths"` // 1 to DriveMaxItems
}

// DriveReadParams reads the beginning of a file, for a preview.
type DriveReadParams struct {
	ID    string   `json:"id"`
	Path  []string `json:"path"`
	Limit int64    `json:"limit"` // bytes, at most DriveMaxRead
}

// DriveUploadParams puts local files and folders into a folder of a share,
// each with its own name. A folder goes with everything in it. Nothing is
// replaced: an upload whose name is taken fails with DriveExists.
type DriveUploadParams struct {
	ID     string   `json:"id"`
	Folder []string `json:"folder"` // the device, its share, and the folders in it
	Files  []string `json:"files"`  // full local paths, 1 to DriveMaxItems
}

type DriveUploadID struct {
	ID     string `json:"id"` // of the account
	Upload string `json:"upload"`
}

// DriveChange is the answer to a mkdir or a rename. Without Problem it worked.
type DriveChange struct {
	Problem string `json:"problem,omitempty"` // as in DriveList, or DriveExists
	Reason  string `json:"reason,omitempty"`
}

// DriveDeleted has an item for each path, in the same order.
type DriveDeleted struct {
	Items []DriveDeletedItem `json:"items"`
}

// DriveDeletedItem was deleted if it has no Problem.
type DriveDeletedItem struct {
	Path    []string `json:"path"`
	Problem string   `json:"problem,omitempty"` // as in DriveList, or DriveFailed
	Reason  string   `json:"reason,omitempty"`
}

// DriveRead is the beginning of a file. The other device chooses it.
type DriveRead struct {
	Data    []byte `json:"data,omitempty"` // base64
	Size    int64  `json:"size"`           // of the whole file, -1 if it is not known
	More    bool   `json:"more,omitempty"` // there is more after Data
	Problem string `json:"problem,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// DriveUploadsBegun has one item for each local path, in the same order.
type DriveUploadsBegun struct {
	Items []DriveUploadBegun `json:"items"`
}

// DriveUploadBegun has either of them.
type DriveUploadBegun struct {
	Upload string `json:"upload,omitempty"` // its ID: it is in the queue
	Error  string `json:"error,omitempty"`  // why it is not
}

// DriveUpload is a local file, or a folder with Tree. Its states are those of
// a download.
type DriveUpload struct {
	ID    string   `json:"id"`
	Path  []string `json:"path"`  // where it goes: the folder and its name
	Local string   `json:"local"` // the local file or folder
	Size  int64    `json:"size"`  // -1 if it is not known yet
	// Loaded is what was sent. Of a folder only whole files count.
	Loaded  int64  `json:"loaded"`
	Speed   int64  `json:"speed"` // bytes per second
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"` // as in DriveList, or DriveExists
	Reason  string `json:"reason,omitempty"`  // of Problem
	Error   string `json:"error,omitempty"`
	// Tree is only set for a folder: AllFiles and AllFolders are what is in
	// it, Files and Folders what was made on the device.
	Tree *DriveSaved `json:"tree,omitempty"`
}
