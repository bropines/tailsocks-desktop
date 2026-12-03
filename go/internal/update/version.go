package update

import (
	"cmp"
	"regexp"
	"strconv"
)

// version is Android's AppVersion: 5.1.0-beta.2 < 5.1.0-beta.10 < 5.1.0 <
// 5.1.1-beta.1. Desktop also has alphas, which come before the betas of the
// same version: 0.1.0-alpha.2 < 0.1.0-beta.1 < 0.1.0.
type version struct {
	major, minor, patch int
	stage               int // stageAlpha, stageBeta or stageRelease
	pre                 int // the number after -alpha. or -beta., 0 in a release
}

const (
	stageAlpha = iota
	stageBeta
	stageRelease
)

var versionName = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})(?:-(alpha|beta)\.(\d{1,9}))?(?:[-+][0-9A-Za-z.+_-]{0,40})?$`)

// parseVersion reads past a "v" and, like Android, past a suffix such as -dev.
// Nothing else may follow: tags become part of an address.
func parseVersion(s string) (v version, ok bool) {
	m := versionName.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	number := func(i int) int {
		n, _ := strconv.Atoi(m[i]) // at most nine digits
		return n
	}
	v = version{number(1), number(2), number(3), stageRelease, 0}
	if m[4] != "" {
		v.stage, v.pre = stageAlpha, number(5)
		if m[4] == "beta" {
			v.stage = stageBeta
		}
	}
	return v, true
}

func (v version) compare(o version) int {
	return cmp.Or(cmp.Compare(v.major, o.major), cmp.Compare(v.minor, o.minor), cmp.Compare(v.patch, o.patch), cmp.Compare(v.stage, o.stage), cmp.Compare(v.pre, o.pre))
}
