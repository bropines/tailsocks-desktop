package tunwin

import "golang.org/x/sys/windows/svc/eventlog"

// NOT CHECKED: nothing in this file has run on Windows, see host_windows.go.

// eventID is for EventCreate.exe, which shows the texts of 1 to 1000 as they
// are.
const eventID = 1

// WriteEvent adds an error to the Application log. Without the source Windows
// takes it too. Then the event viewer says that it has no description, and
// shows the text after that.
func WriteEvent(text string) error {
	l, err := eventlog.Open(ServiceName)
	if err != nil {
		return err
	}
	defer l.Close()
	return l.Error(eventID, text)
}

// SetEventSource tells Windows how to show the entries, or removes that. It
// needs an administrator's rights.
func SetEventSource(on bool) error {
	return setEventSource(on, func() error {
		return eventlog.InstallAsEventCreate(ServiceName, eventlog.Error)
	}, func() error { return eventlog.Remove(ServiceName) })
}
