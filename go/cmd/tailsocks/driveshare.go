package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const driveUsage = `"drive" is one of:
tailsocks drive shares [ACCOUNT] [--json]
tailsocks drive share ACCOUNT NAME FOLDER --yes
tailsocks drive rename ACCOUNT NAME NEW-NAME --yes
tailsocks drive unshare ACCOUNT NAME
tailsocks drive on ACCOUNT --yes
tailsocks drive off ACCOUNT [--yes]`

func (a *app) drive(args []string) error {
	if len(args) == 0 {
		return usageError(driveUsage)
	}
	command, args := args[0], args[1:]
	if command == "shares" {
		return a.driveShares(args)
	}
	c, count, ask := protocol.DriveShareChange{}, 1, true
	switch command {
	case "share":
		c.Action, count = protocol.DriveShareAdd, 3
	case "rename":
		c.Action, count = protocol.DriveShareRename, 3
	case "unshare":
		c.Action, count, ask = protocol.DriveShareRemove, 2, false
	case "on":
		c.Action = protocol.DriveShareOn
	case "off":
		c.Action, ask = protocol.DriveShareTurnOff, false
	default:
		return usageError(driveUsage)
	}
	fs := a.flags()
	yes := false
	if ask || c.Action == protocol.DriveShareTurnOff { // see forgetsShares
		fs.BoolVar(&yes, "yes", false, "")
	}
	names, err := parse(fs, args, count, count)
	if err != nil {
		return err
	}
	if count > 1 {
		c.Name = names[1]
	}
	switch c.Action {
	case protocol.DriveShareAdd:
		if c.Folder, err = filepath.Abs(names[2]); err != nil {
			return err
		}
	case protocol.DriveShareRename:
		c.NewName = names[2]
	}
	return a.changeShares(names[0], c, ask, yes)
}

func (a *app) changeShares(account string, change protocol.DriveShareChange, ask, yes bool) error {
	c, acc, err := a.openAccount(account, a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	change.ID = acc.ID
	apply := protocol.DriveShareApplyParams{Change: change}
	if change.Action == protocol.DriveShareTurnOff && forgetsShares(acc) && !yes {
		fmt.Fprint(a.out, "TailSocks cannot read what you have agreed to share, so nothing is shared now.\n"+
			"This turns sharing off. TailSocks then forgets what you have agreed to, and which folders the names in the list are. "+
			"Remove them from the list and add them again. Your folders and files stay as they are. "+
			"The file that cannot be read stays too, as drive-shares.damaged.json.\n")
		return usageError("nothing was changed, because --yes is missing")
	}
	if ask {
		var plan protocol.DriveSharePlan
		if err := a.call(c, protocol.MethodDriveSharePlan, change, &plan); err != nil {
			return err
		}
		fmt.Fprint(a.out, sharePlanText(acc.Name, plan))
		if !yes && len(plan.Opens) > 0 {
			return usageError("nothing was changed, because --yes is missing")
		}
		apply.Token = plan.Token
	}
	if err := a.call(c, protocol.MethodDriveShareApply, apply, nil); err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, "Done.")
	return err
}

// forgetsShares says whether turning sharing off also forgets the folders. It
// only uses what is known already: usually off must not wait for anything.
func forgetsShares(acc protocol.Account) bool {
	return acc.Sharing != nil && acc.Sharing.Problem == protocol.DriveShareConsent
}

// sharePlanText says what --yes confirms.
func sharePlanText(account string, p protocol.DriveSharePlan) string {
	if len(p.Opens) == 0 {
		return ""
	}
	var out strings.Builder
	fmt.Fprintf(&out, "This opens to the network of %s:\n", clean(account))
	for _, s := range p.Opens {
		fmt.Fprintf(&out, "  %s: %s\n", clean(s.Name), sharePlace(s))
		for _, note := range append(shareWarnings(s), shareAccess(s.Access)) {
			fmt.Fprintf(&out, "    %s\n", note)
		}
	}
	if p.ShieldsUp {
		out.WriteString("The account blocks incoming connections now, so nobody gets there until you allow them.\n")
	}
	out.WriteString("The rules of the network (grants with tailscale.com/cap/drive) decide who may read, and who may also change and DELETE files. " +
		"They can change at any time, and new devices can come. Taildrive has no setting for that on this computer: " +
		"only the rules can make a folder read-only.\n" +
		"Links in a folder work too, also if they lead out of it. What they lead to is then shared as well.\n" +
		"The files are served with your rights, only while TailSocks and this account run. The data folder of TailSocks is never shared. " +
		"Copies of it that are somewhere else are not recognised.\n")
	return out.String()
}

func sharePlace(s protocol.DriveShare) string {
	if s.Real == "" {
		return clean(s.Path)
	}
	return fmt.Sprintf("%s, which is %s", clean(s.Path), clean(s.Real))
}

func shareWarnings(s protocol.DriveShare) (all []string) {
	if s.Home {
		all = append(all, "WARNING: this is your home folder, or has it inside, with keys, passwords and settings of other programs. "+
			"Whoever may write there can also make your programs run something.")
	}
	if s.System {
		all = append(all, "WARNING: this is a folder of the system, or has one inside.")
	}
	if s.Data {
		all = append(all, "WARNING: the data folder of TailSocks is in there. It is left out, and everything else is shared.")
	}
	switch s.State {
	case protocol.DriveShareGone:
		all = append(all, "The folder is not there now. It is shared as soon as it comes back.")
	case protocol.DriveShareDenied:
		all = append(all, "The folder cannot be read now: "+clean(s.Reason))
	case protocol.DriveShareSilent:
		all = append(all, "Nothing is known about the folder: "+clean(s.Reason)+". It is shared as soon as it answers.")
	}
	if s.ReadOnly {
		all = append(all, "You cannot change this folder yourself, but perhaps what is in it.")
	}
	return all
}

func shareAccess(a *protocol.DriveAccess) string {
	if a == nil || a.Problem != "" {
		why := "nobody asked"
		if a != nil {
			why = clean(a.Problem)
		}
		return "Who has access now is not known: " + why
	}
	text := fmt.Sprintf("Devices with access now: %d may read, change and delete, %d may only read", a.Write, a.Read)
	if a.Unchecked > 0 {
		text += fmt.Sprintf(", %d are not checked", a.Unchecked)
	}
	var names []string
	for _, d := range a.Devices {
		name := clean(d.Name)
		if d.User != "" {
			name += " (" + clean(d.User) + ")"
		}
		if d.Write {
			name += " [may change]"
		}
		names = append(names, name)
	}
	if more := a.Read + a.Write - len(a.Devices); more > 0 {
		names = append(names, fmt.Sprintf("+%d", more))
	}
	if len(names) > 0 {
		text += ": " + strings.Join(names, ", ")
	}
	return text
}

func (a *app) driveShares(args []string) error {
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	c, acc, err := a.openAccount(names[0], a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	var v protocol.DriveShares
	if err := a.call(c, protocol.MethodDriveShares, protocol.AccountParams{ID: acc.ID}, &v); err != nil {
		return err
	}
	text := ""
	if *asJSON {
		text, err = jsonText(v, true)
	} else {
		text = sharesText(v, acc.ControlURL != "")
	}
	if err == nil {
		_, err = fmt.Fprint(a.out, text)
	}
	return err
}

func sharesText(v protocol.DriveShares, ownServer bool) string {
	var out strings.Builder
	state, problem := "off", "Not possible now: "
	if v.On {
		state = "on"
	}
	switch v.Problem {
	case protocol.DriveShareConsent:
		state, problem = "not known", "Nothing is shared. "+`"tailsocks drive off" helps, and first says what it forgets: `
	case protocol.DriveShareRunning, protocol.DriveShareUnsaved:
		problem = "WARNING: "
	}
	fmt.Fprintf(&out, "Sharing: %s\n", state)
	if v.Problem != "" {
		out.WriteString(problem + clean(v.Reason) + "\n")
	}
	if v.Problem == protocol.DriveShareNotAllowed {
		out.WriteString(`The administrator of the network can give this device the attribute "drive:share" in "nodeAttrs".` + "\n")
		if ownServer {
			out.WriteString("This account has its own control server. Headscale often has no Taildrive.\n")
		}
	}
	if v.ShieldsUp {
		out.WriteString("The account blocks incoming connections, so nobody gets to the folders.\n")
	}
	switch {
	case !v.Known:
		out.WriteString("The folders are not known.\n")
	case len(v.Shares) == 0:
		out.WriteString("There are no folders.\n")
	default:
		rows := [][]string{{"NAME", "FOLDER", "STATE"}}
		for _, s := range v.Shares {
			rows = append(rows, []string{s.Name, sharePlace(s), shareState(s)})
		}
		out.WriteString(table(rows))
		for _, s := range v.Shares {
			if s.State == protocol.DriveShareServed {
				for _, note := range append(shareWarnings(s), shareAccess(s.Access)) {
					fmt.Fprintf(&out, "%s: %s\n", clean(s.Name), note)
				}
			}
		}
	}
	return out.String()
}

func shareState(s protocol.DriveShare) string {
	switch s.State {
	case protocol.DriveShareServed:
		return "shared"
	case protocol.DriveShareOff:
		return "not shared now"
	case protocol.DriveShareNew:
		return `not shared: another program added or changed it, see "drive on"`
	case protocol.DriveShareGone:
		return "the folder is gone"
	case protocol.DriveShareDenied:
		return "cannot be read: " + clean(s.Reason)
	case protocol.DriveShareSilent:
		return "not known: " + clean(s.Reason)
	case protocol.DriveShareOurs:
		return "never shared: it belongs to TailSocks"
	}
	return "not known: " + clean(s.State)
}
