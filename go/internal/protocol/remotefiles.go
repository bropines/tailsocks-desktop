package protocol

// Listing received files waiting on a managed Android device and browsing its
// storage. No file bytes cross this channel: fetching a file asks the device
// to send it through Taildrop.
const (
	MethodRemoteFiles   = "remote.files"   // DeviceParams -> RemoteFiles
	MethodRemoteStorage = "remote.storage" // RemoteStorageParams -> RemoteStorage
)

// RemoteFile is a received Taildrop file waiting inside the device's app.
type RemoteFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mod_time,omitempty"`
}

// RemoteFiles has Files or Refused.
type RemoteFiles struct {
	Files   []RemoteFile   `json:"files,omitempty"`
	Refused *RemoteRefusal `json:"refused,omitempty"`
}

type RemoteStorageParams struct {
	ID     string `json:"id"` // of the account
	Node   string `json:"node"`
	Path   string `json:"path,omitempty"` // "" for storage roots
	Offset int    `json:"offset,omitempty"`
}

// RemoteStorageRoot is a storage volume on the managed device.
type RemoteStorageRoot struct {
	Kind  string `json:"kind"` // "primary", "removable", "volume"
	Name  string `json:"name"`
	Path  string `json:"path"`
	Free  int64  `json:"free"`
	Total int64  `json:"total"`
}

// RemoteStorageEntry is a folder or file inside a storage listing.
type RemoteStorageEntry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir,omitempty"`
	Size int64  `json:"size"`
	Time int64  `json:"time,omitempty"`
}

// RemoteStorage has roots (when Path was "") or entries, or Refused.
type RemoteStorage struct {
	Path       string               `json:"path,omitempty"`
	Parent     string               `json:"parent,omitempty"`
	Roots      []RemoteStorageRoot  `json:"roots,omitempty"`
	Entries    []RemoteStorageEntry `json:"entries,omitempty"`
	Offset     int                  `json:"offset,omitempty"`
	NextOffset int                  `json:"next_offset,omitempty"`
	Truncated  bool                 `json:"truncated,omitempty"`
	Limited    bool                 `json:"limited,omitempty"`
	Refused    *RemoteRefusal       `json:"refused,omitempty"`
}
