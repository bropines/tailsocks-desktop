package doctor

import (
	"io/fs"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

var errNotExist = fs.ErrNotExist

type finding struct {
	state, text, advice string // {name} in the texts is one of the args
}

const (
	ok      = protocol.CheckOK
	problem = protocol.CheckProblem
	unknown = protocol.CheckUnknown

	restartAccount = "Stop this account and start it again. This ends the connections through its proxies."
	reinstall      = "Install TailSocks again."
	dataFolder     = "Move nothing while TailSocks runs. Turn it off with its accounts first."
)

// findings are all codes. The app translates them: there is a message
// diag-check-CODE in i18n, and diag-check-CODE-advice if there is advice. A
// test compares them.
var findings = map[string]finding{
	"check-not-finished": {unknown, "This check did not finish in time.", "Try again. A disk or a network folder may not answer."},
	"check-failed":       {unknown, "This check failed: {reason}", ""},

	"layer-ok":      {ok, "The background program of TailSocks has the same version number as this program ({version}).", ""},
	"layer-old":     {problem, "The running background program of TailSocks ({version}) is older than this program ({client}).", "Click “Replace” at the top of the TailSocks window. A running account restarts once if tailscaled or its start settings have changed, and its connections break for a moment."},
	"layer-new":     {problem, "This program ({client}) is older than the running background program of TailSocks ({version}).", "Start the new version of this program."},
	"layer-unknown": {unknown, "The versions cannot be compared. Background program: {version}, this program: {client}", ""},

	"tailscaled-ok":      {ok, "The tailscaled of TailSocks is there ({version}).", ""},
	"tailscaled-missing": {problem, "tailscaled is missing: {path}", reinstall},
	"tailscaled-other":   {problem, "The tailscaled next to TailSocks is not made for it ({version}). It does not know the kill switch.", reinstall},
	"tailscaled-version": {problem, "tailscaled has the version {version}, but TailSocks needs {wanted}.", reinstall},
	"tailscaled-unknown": {unknown, "The version of tailscaled is not known: {reason}", ""},

	"daemon-ok":      {ok, "The running tailscaled has the right version ({version}).", ""},
	"daemon-other":   {problem, "The running tailscaled is not made for TailSocks ({version}). It does not know the kill switch.", restartAccount},
	"daemon-version": {problem, "The running tailscaled still has the version {version}, not {wanted}.", restartAccount},
	"daemon-unknown": {unknown, "The version of the running tailscaled is not known: {reason}", ""},

	"rights-ok":      {ok, "Only you can open the data folder.", ""},
	"rights-open":    {problem, "Not only you have rights to this: {path}. Other users of this computer may be able to see or change something there.", "Allow only yourself to open the data folder."},
	"rights-owner":   {problem, "This belongs to another user: {path}", "Make yourself the owner. This happens after a start as an administrator."},
	"rights-unknown": {unknown, "It is not known who can open the data folder: {reason}", ""},

	"write-ok":      {ok, "The rights of the data folder allow writing.", ""},
	"write-no":      {problem, "TailSocks may not write to {path}", "Allow yourself to write there, and check that the disk is not read-only."},
	"write-unknown": {unknown, "It is not known whether TailSocks can write to its data folder: {reason}", ""},

	"space-ok":      {ok, "The data folder has {free} MB of free space.", ""},
	"space-low":     {problem, "The data folder has only {free} MB of free space. Without space settings and keys cannot be saved.", "Free some space."},
	"space-unknown": {unknown, "The free space is not known: {reason}", ""},

	"place-ok":      {ok, "The data folder is on a local disk, and not in a known folder of OneDrive or iCloud Drive.", ""},
	"place-network": {problem, "The data folder is in a network folder ({name}). Settings and keys may get lost there.", dataFolder},
	"place-cloud":   {problem, "The data folder is in {name}. This copies the keys, and two computers must never use the same ones.", dataFolder},
	"place-unknown": {unknown, "It is not known whether the data folder is on a local disk: {reason}", ""},

	"ports-unknown":        {unknown, "It is not known which ports are in use: {reason}", ""},
	"port-ours":            {ok, "The account's tailscaled uses its port {port}.", ""},
	"port-free":            {ok, "The port {port} is free.", ""},
	"port-others-unknown":  {unknown, "None of your programs uses the port {port}. The system does not say whether a program of another user does.", "If one does, the account says so when it starts."},
	"port-missing":         {problem, "tailscaled runs, but nothing listens on its port {port}.", "If it has not just started, look into its log."},
	"port-busy":            {problem, "Another program uses the port {port}: {process}", "End that program. Until then this account may not start."},
	"port-busy-unknown":    {problem, "Another program uses the port {port}. Its name is not known.", "It may belong to another user. Until it ends, this account may not start."},
	"port-user-unknown":    {unknown, "The port {port} is in use. It is not known whether by this account's tailscaled.", ""},
	"port-account-unknown": {unknown, "It is not known who should use the port {port}, because the account's tailscaled is not known: {reason}", ""},

	"tailscale-none":      {ok, "There is no sign of another Tailscale client.", ""},
	"tailscale-installed": {ok, "Another Tailscale client is installed but does not run: {what}", ""},
	"tailscale-running": {ok, "Another Tailscale client runs: {what}. Both can be used at the same time.",
		"This computer can be there twice in one network, with similar names. If the other client uses an exit node or routes to other networks, the connections of TailSocks go through them too."},
	"tailscale-unclear": {unknown, "It is not known whether this tailscaled belongs to TailSocks: {what}. {reason}", ""},
	"tailscale-unknown": {unknown, "It is not known whether another Tailscale client runs: {reason}", ""},

	"netbird-running": {ok, "NetBird runs: {what}. TailSocks works next to it.",
		"Both may use addresses from 100.64.0.0/10. With the kill switch, TailSocks then refuses the addresses of NetBird unless you allow its network under the kill switch in the settings."},

	"clock-maybe-wrong": {problem, "tailscaled says that a server's certificate is not valid at this time. This computer's clock may be wrong.", "Check the date, the time and the time zone."},

	"byedpi-ok": {ok, "The ByeDPI of this package is there.", ""},
	"byedpi-missing": {problem, "An account uses the ByeDPI of this package, but it is not there or cannot be run. The account does not start without it.",
		"Install TailSocks again. If this package has no ByeDPI, choose its program in the settings of the account or turn ByeDPI off there."},
	"share-ok":      {ok, "Shared folders that other devices can use: {count}. The rules of the network decide who may read or change them.", ""},
	"share-shields": {ok, "Folders are shared, but the account blocks incoming connections, so nobody gets to them.", ""},
	"share-problem": {problem, "Sharing folders is on, but none is shared: {reason}", "The page with the shared folders says what can be done."},
	"share-folder":  {problem, "Shared folders that are gone or cannot be used: {count}", "Bring them back, or remove them from the shared folders."},
	"share-new":     {problem, "Folders that another program has added or changed: {count}. They are not shared.", "Look at them on the page with the shared folders. Agree to them there, or remove them."},
	"lan-open":      {ok, "The proxies are open to the local network at: {addresses}. Everybody there can connect, but needs the password, which is sent unencrypted.", ""},
	"lan-closed": {problem, "The proxies are closed to the local network at {address}: {reason}",
		"If this is the network that you meant, open the address again in the settings of the proxies. On this computer they still work."},
	"lan-unknown": {unknown, "It is not known whether the proxies are open to the local network at {address}.", ""},
	"lan-problem": {problem, "Access from the local network has a problem: {reason}", "Close it in the settings of the proxies until this is solved."},

	"dpi-both": {problem, "ByeDPI is on in an account, and this program also changes connections to get around blocking: {what}. Together they can break connections.",
		"If the control server cannot be reached, turn off one of them."},
	"dpi-other":   {ok, "This program changes connections to get around blocking: {what}. ByeDPI is off in all accounts, so they cannot disturb each other.", ""},
	"dpi-unknown": {unknown, "ByeDPI is on in an account. It is not known whether another program, such as zapret or GoodbyeDPI, also changes connections: {reason}", ""},
}
