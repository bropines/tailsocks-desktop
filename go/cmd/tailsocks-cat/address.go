package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
)

// noMap is for every place where the library could look for the list of
// relays by itself. Nothing can be asked with it. It should never be needed:
// a tunnel only starts with the details of its relay.
const noMap = "none:"

// parse reads an address, which is from outside, and connects to nothing. Its
// errors have nothing of the address.
func parse(address string) (ci tailcat.ConnInfo, err error) {
	if len(address) > cat.MaxAddress {
		return ci, fmt.Errorf("a TailCat address has at most %d characters", cat.MaxAddress)
	}
	ci, err = tailcat.ParseAddr(tailcat.Addr(address))
	switch {
	case err != nil || ci.ServerPublic.IsZero():
		return ci, errors.New("this is not a TailCat address (tc…)")
	case ci.ServerDiscoPublic.IsZero():
		return ci, errors.New("the address is from an old version of tailcat. Make a new one with a current version")
	case len(ci.Region) > 1:
		return ci, errors.New("the address has more than one relay")
	case len(ci.Region) == 1:
		return ci, cat.CheckRelay(ci.Region[0])
	case ci.RegionID <= 0:
		return ci, errors.New("the address has no relay")
	}
	return ci, nil
}

func readAddress(address string) (info cat.AddressInfo, err error) {
	ci, err := parse(address)
	if err != nil {
		return info, err
	}
	if len(ci.Region) == 1 {
		info.Relay = ci.Region[0]
	} else {
		info.Region = int64(ci.RegionID)
	}
	return info, nil
}

// fullAddress has the details of the relay, so that the library asks nobody.
func fullAddress(address string, relay *tailcfg.DERPRegion) (tailcat.Addr, error) {
	ci, err := parse(address)
	if err != nil {
		return "", err
	}
	if len(ci.Region) == 1 {
		return tailcat.Addr(address), nil
	}
	if relay == nil {
		return "", errors.New("it is not known where the relay is")
	}
	ci.Region, ci.RegionID = []*tailcfg.DERPRegion{relay}, 0
	return ci.Addr(), nil
}

// sameSite keeps the library with the site that the user's question has
// named. Its own client would follow a redirect to any other one.
func sameSite(r *http.Request, via []*http.Request) error {
	if first := via[0].URL; r.URL.Host != first.Host || r.URL.Scheme != first.Scheme {
		return fmt.Errorf("%s sends to another site, %s, which is not asked", first.Host, r.URL.Host)
	}
	if len(via) >= 5 {
		return errors.New("there are too many redirects")
	}
	return nil
}

// relays asks for the list, and leaves out what cannot be used.
func relays(ctx context.Context, r cat.LookupRequest, opts ...any) (*tailcfg.DERPMap, error) {
	http.DefaultClient.CheckRedirect = sameSite
	site := cmp.Or(r.Map, cat.MapURL)
	dm, err := tailcat.FetchDERPMap(ctx, append(opts, tailcat.DERPMapURL(site))...)
	if err != nil {
		return nil, fmt.Errorf("the list of relays could not be read: %w", err)
	}
	for id, region := range dm.Regions {
		if cat.CheckRelay(region) != nil {
			delete(dm.Regions, id)
		}
	}
	return dm, nil
}

func lookup(ctx context.Context, r cat.LookupRequest) (*tailcfg.DERPRegion, error) {
	dm, err := relays(ctx, r)
	if err != nil {
		return nil, err
	}
	region := dm.Regions[tailcfg.DERPRegionID(r.Region)]
	if region == nil {
		return nil, fmt.Errorf("the list has no relay %d any more. The server needs a new address", r.Region)
	}
	return region, nil
}

// create makes the identity of a server. It picks the relay once, like
// TailcatServerCreateKey in Android's appctr/tailcat_server.go (c2224f4b), so
// the address stays the same.
func create(ctx context.Context, r cat.LookupRequest) (k cat.ServerKey, err error) {
	dm, err := relays(ctx, r, tailcat.ExpandForServer)
	if err != nil {
		return k, err
	}
	id, err := tailcat.PickBestRegion(ctx, dm)
	if err != nil {
		return k, fmt.Errorf("the nearest relay could not be found: %w", err)
	}
	region := dm.Regions[id]
	if region == nil {
		return k, errors.New("no relay has answered")
	}
	private := tailcat.NewPrivateKey()
	private.Public.RegionID = id
	text, err := private.Private.MarshalText()
	if err != nil {
		return k, err
	}
	psk, err := private.Public.PresharedKey.MarshalText()
	if err != nil {
		return k, err
	}
	return cat.ServerKey{Private: string(text), PSK: string(psk), Address: string(private.Public.Addr()), Relay: region}, nil
}
