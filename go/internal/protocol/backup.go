package protocol

import "encoding/json"

// An encrypted backup of the settings, see docs/BACKUP.md. It has passwords of
// the user's own proxies, but never a key of a node, and nothing reads
// tailscaled.state for it.
//
// The app chooses the file, reads and writes it, and sends what is in it: on
// macOS the permission for a chosen file belongs to the app that asked. The
// layer makes the content, and only it ever decrypts one. The password is only
// in these requests.
const (
	MethodBackupCreate  = "backup.create"  // BackupCreateParams -> BackupFile; it changes nothing
	MethodBackupInspect = "backup.inspect" // BackupInspectParams -> BackupContents; it changes nothing
	MethodBackupRestore = "backup.restore" // BackupRestoreParams -> BackupRestored
	// BackupPresetsParams -> BackupPresetsImported. It changes only the saved
	// proxies: never an account, not even one that uses such a proxy.
	MethodBackupPresets = "backup.proxy_presets"
)

// MaxBackup is the longest file, in bytes. As base64 it fits into a request.
const MaxBackup = 512 << 10

// Error codes of these methods. After each of them nothing has changed.
const (
	// CodeBackupPassword: the password is wrong, or the file was changed or
	// cut off. Nobody can tell which.
	CodeBackupPassword = "backup_password"
	CodeBackupFile     = "backup_file"    // the file cannot be used, and Message says why
	CodeBackupForeign  = "backup_foreign" // it is no such file, perhaps one from the phone
	// CodeBackupChanged: the file, or what it would change, is not what
	// MethodBackupInspect has shown.
	CodeBackupChanged = "backup_changed"
	// CodeBackupNothing: MethodBackupPresets could not write something, and
	// put everything back. Message says why.
	CodeBackupNothing = "backup_nothing"
)

type BackupCreateParams struct {
	Password string `json:"password"`
	// App are the app's own settings: flags, numbers and single words.
	App map[string]json.RawMessage `json:"app,omitempty"`
}

type BackupFile struct {
	Data []byte `json:"data"`
	Hash string `json:"hash"`
	// Unknown are the names of accounts whose BackupPrefs are not in it,
	// because only a running tailscaled that is logged in knows them.
	Unknown []string `json:"unknown"`
	// HasPresets says that all saved proxies are in it, also if there are
	// none. An older layer leaves them out.
	HasPresets bool `json:"has_proxy_presets,omitempty"`
}

type BackupInspectParams struct {
	Data     []byte `json:"data"`
	Password string `json:"password"`
	// Targets are the IDs of the accounts that would get the settings of each
	// account of the file. "" and a missing one are a new account.
	Targets []string `json:"targets,omitempty"`
}

// BackupContents has no password. All texts in it come from the file.
type BackupContents struct {
	Hash     string                     `json:"hash"` // of the whole file
	Version  string                     `json:"app_version"`
	App      map[string]json.RawMessage `json:"app"`
	Accounts []BackupAccount            `json:"accounts"`
	Presets  []BackupPreset             `json:"proxy_presets,omitempty"`
	// PresetsPlan is for BackupPresetsParams. It is missing without presets,
	// and with PresetsProblem: that is why they cannot be imported now.
	PresetsPlan    string `json:"proxy_presets_plan,omitempty"`
	PresetsProblem string `json:"proxy_presets_problem,omitempty"`
}

// BackupPreset is a saved proxy of the file, and what its import would do.
type BackupPreset struct {
	Name  string `json:"name"`
	Proxy string `json:"proxy"`           // without its user name and password
	Login bool   `json:"login,omitempty"` // it has a user name or a password
	// Action is one of the following. A client must accept other ones, and
	// not ask about them.
	Action string `json:"action,omitempty"`
	// Here is the name of one that is here with the same address. It has
	// another login, if Action is not BackupPresetSame.
	Here string `json:"here,omitempty"`
	// Now is the address of the one that would be replaced, like Proxy.
	Now string `json:"now,omitempty"`
}

const (
	BackupPresetAdd = "add"
	// BackupPresetReplace: one that is here has this name. It is only replaced
	// if the user wants that.
	BackupPresetReplace = "replace"
	// BackupPresetSame: the same proxy with the same login is here, perhaps
	// with another name. It stays as it is.
	BackupPresetSame = "same"
	// BackupPresetSeveral: several have this name, here or in the file, so it
	// is not clear which one to replace. It is left out.
	BackupPresetSeveral = "several"
)

// BackupPresetsParams must agree with what MethodBackupInspect has shown.
type BackupPresetsParams struct {
	Data     []byte `json:"data"`
	Password string `json:"password"`
	Hash     string `json:"hash"`
	Plan     string `json:"plan"`
	// Replace are the places in the file of those with BackupPresetReplace
	// that the user wants. The others of them are left out.
	Replace []int `json:"replace,omitempty"`
}

// BackupPresetsImported means that all of it was done in one step.
type BackupPresetsImported struct {
	Added    int `json:"added"`
	Replaced int `json:"replaced"`
	// Warning is what did not work after that, such as deleting an old one.
	// The layer tries it again, and nobody gets an old one any more.
	Warning string `json:"warning,omitempty"`
}

// BackupAccount is one of the file, and what its restore into Target would do.
type BackupAccount struct {
	Name       string `json:"name"`
	ControlURL string `json:"control_url,omitempty"` // only a new account gets it
	Target     string `json:"target,omitempty"`
	// Problem is why it cannot be restored there now, or "". Then there is no
	// Plan.
	Problem string         `json:"problem,omitempty"`
	Plan    string         `json:"plan,omitempty"` // for BackupRestoreParams
	Changes []BackupChange `json:"changes"`
}

// BackupChange is a setting that would get another value. Its key is that of
// the app's export without secrets, or "proxy_password".
type BackupChange struct {
	Key string          `json:"key"`
	Now json.RawMessage `json:"now,omitempty"` // of a new account its default; missing if it is not known
	New json.RawMessage `json:"new"`
	// Weaker needs its own yes. What cannot be compared is weaker too.
	Weaker bool `json:"weaker,omitempty"`
	// Blocked is why it cannot be restored: it stays as it is. A client must
	// accept other codes.
	Blocked string `json:"blocked,omitempty"`
	Reason  string `json:"reason,omitempty"` // of BackupPort
	// Login: there is another user name or password.
	Login bool `json:"login,omitempty"`
	// ClosesLAN: this also closes the proxies to the local network, and
	// forgets its addresses. Only the user opens them again.
	ClosesLAN bool `json:"closes_lan,omitempty"`
}

const (
	// BackupNeedsPassword: no proxy is opened to the tailnet without a
	// password, and an open one keeps it.
	BackupNeedsPassword = "needs_password"
	// BackupNeedsRunning: only a running tailscaled changes it.
	BackupNeedsRunning = "needs_running"
	BackupPort         = "port" // a port of TailSocks is among them
)

// BackupRestoreParams must agree with what MethodBackupInspect has shown: each
// weaker change is in Allow, or in Keep and then not made.
type BackupRestoreParams struct {
	Data     []byte   `json:"data"`
	Password string   `json:"password"`
	Hash     string   `json:"hash"`
	Account  int      `json:"account"` // its place in the file
	Target   string   `json:"target,omitempty"`
	Plan     string   `json:"plan"`
	Allow    []string `json:"allow,omitempty"`
	Keep     []string `json:"keep,omitempty"`
}

// BackupRestored means that everything is saved. Nothing was started. A new
// account needs a login.
type BackupRestored struct {
	ID string `json:"id"`
	// Warning is what did not work after that, such as deleting an old
	// password.
	Warning string `json:"warning,omitempty"`
}
