package tunwin

// What Windows' service manager and a service say to each other, without
// Windows' types, so that the order can be tested everywhere.

// Report is a state that the service tells the manager.
type Report int

const (
	Starting Report = iota // it must say this at once
	Running                // from now on a stop is accepted
	Stopping               // with the time that the stop may take
)

// UnderManager runs serve as a service. stop gets a value when the manager
// asks the service to stop, or when the computer is about to shut down.
// serve must call ready when it can be stopped, and return once tailscaled
// has ended. failed tells the manager that the service did not end as asked:
// it could not start, the stop went wrong, or it ended by itself, which a
// service that guards a kill switch must never do silently.
func UnderManager(stop <-chan struct{}, report func(Report), serve func(stop <-chan struct{}, ready func()) error) (failed bool) {
	report(Starting)
	end, ready, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() { done <- serve(end, func() { close(ready) }) }()
	select {
	case <-ready:
	case <-done:
		return true // also without an error: nobody asked it to end
	}
	report(Running)
	select {
	case <-done:
		return true
	case <-stop:
	}
	report(Stopping)
	close(end)
	return <-done != nil
}
