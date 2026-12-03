package supervisor

// ControlProxy returns the stored proxy for the control server with its
// password, for a preset. It must never go to a client. The lock keeps the
// two together.
func (i *Instance) ControlProxy() (address, password string, err error) {
	i.op.Lock()
	defer i.op.Unlock()
	o := i.options()
	password, err = controlPassword(i.cfg.Dir(i.acc.ID), o)
	return o.ControlProxy, password, err
}
