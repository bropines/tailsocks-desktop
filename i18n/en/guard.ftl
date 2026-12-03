# Messages start with "guard-". They are about the kill switch beside an exit node that is gone.

guard-title = Direct connections
guard-line = Allowed: the exit node is not available
guard-info = The selected exit node is not available and the kill switch is off, so programs that use this account's proxy may connect directly. With the kill switch on they are refused until an exit node works again.
guard-turn-on = Turn on kill switch
guard-question = Turn on the kill switch of { $name }?
guard-confirm = Turn on
guard-blocks = Connections and name lookups through this account's proxy will be refused while there is no route through the exit node, until it is back or you choose another one.
guard-direct = Go direct until it is back
guard-direct-line = None is selected now, and the same exit node again when it is back
guard-direct-info = Programs that use this account's proxy then connect directly and show this computer's address. TailSocks selects the same exit node again by itself when it is back. Your own choice of an exit node, or a stop of the account, ends the waiting. Only while the kill switch is off.
guard-direct-go = Go direct
guard-waiting = Direct until { $name } is back
guard-waiting-line = Directly: waiting for the exit node
guard-waiting-auto = Directly by itself: waiting for the exit node
guard-waiting-ending = Selecting the exit node again
guard-waiting-info = No exit node is selected, so programs that use this account's proxy connect directly. TailSocks selects this exit node again by itself as soon as it is back, or at once if you turn the kill switch on or stop the account.
guard-return = Select it again now
