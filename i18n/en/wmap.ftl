# Messages start with "wmap-". They are about the world map of exit nodes.
# The zoom buttons and "Try again" are those of the tailnet map ("tmap-").

wmap-open = World map
wmap-open-line = Exit nodes by place
wmap-title = World map of exit nodes
wmap-info = Each mark is a place that has exit nodes. The place is what the exit nodes say about themselves: nothing is looked up on the internet, and no map is loaded from it.
    A mark with a number is places that are too close to be told apart at this zoom, and the number is their exit nodes. Click it to zoom in. Where zooming cannot part them, it lists them.
    A dot with a ring around it is a place that is listed under the map. A dot with two rings is the place of the exit node in use.
    Click a place to list its exit nodes, and a row to use one: it is the same choice as on the page of exit nodes.
    Drag the map to move it. The wheel, Ctrl and the wheel, a pinch and the buttons zoom. With the keyboard: arrows move, plus and minus zoom, 0 shows all places.
    An exit node that says no place is not on the map. It is in the list of exit nodes, and the map says how many there are.
wmap-count = { $places } places, { $nodes } exit nodes
wmap-name = World map of exit nodes: { $places } places, { $nodes } exit nodes. The marks can be reached with the Tab key. The list of exit nodes has all of them.
wmap-marker = { $place }, exit nodes: { $count }
wmap-area = Exit nodes together: { $count }
wmap-hint = Choose a place on the map to see its exit nodes.
wmap-unplaced = Exit nodes without a place: { $count }. They are in the list of exit nodes.
wmap-show-list = Show the list
wmap-none = No exit node says where it is
wmap-none-line = They are all in the list of exit nodes.
wmap-places-failed = Places could not be asked for: { $reason }
wmap-asking = Asking where the exit nodes are
wmap-unknown = Places are not known now.
