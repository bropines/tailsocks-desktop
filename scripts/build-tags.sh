# Sourced by everything that builds tailscale or tailscaled.
# - clientupdate would install the official client over ours.
# - captiveportal asks controlplane.tailscale.com, login.tailscale.com and DERP
#   servers whenever the connection breaks. It goes directly, around the proxy
#   for the control server, and also if the control server is a Headscale.
#   The Android app leaves it out too.
# - webclient is the web page of "tailscale web". Nothing in TailSocks opens
#   it, and it brings a font and JavaScript whose licences the packages would
#   need. "tailscale web" is not there, and --webclient changes nothing, see
#   patches/desktop/99b.
TS_TAGS=ts_omit_clientupdate,ts_omit_captiveportal,ts_omit_webclient
