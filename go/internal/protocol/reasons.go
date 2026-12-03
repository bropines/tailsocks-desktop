package protocol

// Reasons of problems, for a short text in the user's language: for
// Account.ProblemCode, ByeDPI.ProblemCode, Reach.ReasonCode,
// ReachStopped.ReasonCode, ReachStopped.NotSavedCode, Taildrop.ProblemCode,
// Send.Reason and ReceivedFile.Reason. Each comes with the layer's own words,
// which a client must still show, and others may come: for those it has only
// these words. The words have the paths, ports and names, and the codes never do.
//
// The app has a text in all languages for each of them: "why-" and the code. A
// test there reads this file, so write each one like the others.
const (
	ReasonDisk = "disk" // the disk is full, or the user's share of it

	// Of an account that does not start, or of its tailscaled.
	ReasonPort            = "port"
	ReasonClosing         = "closing" // its ports could not be closed to the tailnets
	ReasonByeDPI          = "byedpi"
	ReasonByeDPIProgram   = "byedpi_program"
	ReasonByeDPIStop      = "byedpi_stop"
	ReasonByeDPIStart     = "byedpi_start"
	ReasonByeDPIEnded     = "byedpi_ended"
	ReasonByeDPIProcess   = "byedpi_process"
	ReasonControlPassword = "control_password"
	ReasonProxyPassword   = "proxy_password"
	ReasonKillSwitch      = "kill_switch" // the networks that it allows
	ReasonCoreStart       = "core_start"
	ReasonCoreEnded       = "core_ended"
	ReasonCoreSilent      = "core_silent"
	ReasonCoreStatus      = "core_status" // its devices cannot be read
	ReasonCoreUnknown     = "core_unknown"
	ReasonProcess         = "process" // it is not certain which one runs
	ReasonStop            = "stop"
	ReasonReachWrite      = "reach_write"
	ReasonStopSave        = "stop_save"
	ReasonReachStop       = "reach_stop"
	ReasonRestartCore     = "restart_core"
	ReasonRestartPorts    = "restart_ports"
	ReasonLogs            = "logs"  // the tailnet requires them
	ReasonLogin           = "login" // it still needs one, and tailscaled says why

	// Of Taildrop.
	ReasonFolder       = "folder"
	ReasonFolderNone   = "folder_none"
	ReasonFileList     = "file_list"
	ReasonFile         = "file"
	ReasonFileChanged  = "file_changed"
	ReasonFileName     = "file_name"
	ReasonRefused      = "refused"
	ReasonNotAllowed   = "not_allowed"
	ReasonConnection   = "connection"
	ReasonDeviceSilent = "device_silent"
	ReasonStopped      = "stopped"
	ReasonDisconnected = "disconnected"
	ReasonLoggedOut    = "logged_out"
	ReasonEnded        = "ended"
	ReasonIncomplete   = "incomplete"
)
