package account

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The cases are those of Android's ByeDpiFlagsTest.kt (c2224f4b).
func TestByeDPIFlags(t *testing.T) {
	builtIn := strings.Fields(DefaultByeDPI)
	for _, tt := range []struct {
		flags        string
		use, ignored []string // nil for the built-in ones
	}{
		{DefaultByeDPI, builtIn, nil},
		{"", nil, nil},
		{"   ", nil, nil},
		{"\n\t", nil, nil},
		{"  -s1   -d 3+s --tlsrec=1+s -NU ", []string{"-s1", "-d", "3+s", "--tlsrec=1+s", "-NU"}, nil},
		{"-s1 -H /home/hosts.txt -i 0.0.0.0 -d1", []string{"-s1", "-d1"}, []string{"-H", "/home/hosts.txt", "-i", "0.0.0.0"}},
		{"-i 0.0.0.0 --daemon -w /data/x", nil, []string{"-i", "0.0.0.0", "--daemon", "-w", "/data/x"}},
		// Whether a value makes sense only ByeDPI knows.
		{"-s 1 -d split -r", []string{"-s", "1", "-d", "split", "-r"}, nil},
	} {
		use, ignored, isBuiltIn := ChooseByeDPI(tt.flags)
		want := tt.use
		if want == nil {
			want = builtIn
		}
		if !slices.Equal(use, want) || !slices.Equal(ignored, tt.ignored) || isBuiltIn != (tt.use == nil) {
			t.Errorf("%q: %q, ignored %q, built in: %v", tt.flags, use, ignored, isBuiltIn)
		}
	}
	for _, word := range builtIn {
		if len(word) < 3 || word[0] != '-' || word[1] == '-' {
			t.Errorf("%s has no value of its own", word)
		}
	}
}

// Words are read as getopt_long reads them.
func TestSplitByeDPI(t *testing.T) {
	for _, tt := range []struct{ flags, rejected string }{
		{"-NUX", ""},
		{"-ND", "-ND"},
		{"-Ni 0.0.0.0", "-Ni 0.0.0.0"}, // the value goes with it
		{"-Ni0.0.0.0", "-Ni0.0.0.0"},
		{"-N1U", "-N1U"},
		{"-Nя", "-Nя"},
		{"--tlsrec 1+s --tlsr=1+s --disor 1", ""},
		{"--dis 1", "--dis 1"}, // disorder or disoob
		{"--p 1", "--p 1"},
		{"--pidfile=/data/x", "--pidfile=/data/x"},
		{"--ip=0.0.0.0 -p 80 --port 80 -E -I 1.2.3.4", "--ip=0.0.0.0 -p 80 --port 80 -E -I 1.2.3.4"},
		{"--cache-file x -y x -j x -P x -C 1.2.3.4:5 --connect-to=1.2.3.4:5", "--cache-file x -y x -j x -P x -C 1.2.3.4:5 --connect-to=1.2.3.4:5"},
		{"-d1 split", "split"},
		{"-- -s1", "--"},
		{"-", "-"},
		{"--=x", "--=x"},
		// --fake-data is a file, unless it begins with a colon.
		{`-l :\x16\x03 --fake-data=:abc`, ""},
		{"-l /etc/x --fake-data=/etc/hosts -l", "-l /etc/x --fake-data=/etc/hosts -l"},
		{"-z5 --await-int 5 --rst -N0", ""},
	} {
		accepted, rejected := SplitByeDPI(tt.flags)
		if got := strings.Join(rejected, " "); got != tt.rejected {
			t.Errorf("%q: rejected %q, want %q", tt.flags, got, tt.rejected)
		}
		if n := len(accepted) + len(rejected); n != len(strings.Fields(tt.flags)) {
			t.Errorf("%q: %d words are left", tt.flags, n)
		}
	}
}

// Flags whose meaning has changed are never used, also not if they were saved
// before. The user has to say which meaning it is.
func TestByeDPIChangedMeaning(t *testing.T) {
	for _, tt := range []struct{ flags, rejected, say string }{
		{"-s1 -W 5", "-W 5", "--await-int"},
		{"-W5 -s1", "-W5", "--tls-timeout"},
		{"-W 5:1:3 -s1", "-W 5:1:3", "-W"},
		{"-s1 -NZW 5", "-NZW 5", "-W"},
		{"-s1 -W", "-W", "-W"},
		{"-T 5:1:3:100", "-T 5:1:3:100", "-T"},
		{"-NT5:1000", "-NT5:1000", "--tcp-timeout"},
		// Its value is never read as an option.
		{"--timeout -s1 -d1", "--timeout -s1", "--timeout"},
		{"--timeout=5 --ti 5 --timeo=5:1", "--timeout=5 --ti 5 --timeo=5:1", "--timeout"},
		{"-T 5 -T5 -T 0.5", "", ""},
		{"--tcp-timeout=5:1000 --tcp-t 5:1000", "", ""},
		{"--tls-timeout=5:1:1000 --tls-t 5 --await-int=5 --awa 5 -z 5", "", ""},
		{"-n -W -s1", "", ""}, // the name of a site
		{"-# -T5:1", "", ""},  // a comment
	} {
		accepted, rejected := SplitByeDPI(tt.flags)
		use, ignored, builtIn := ChooseByeDPI(tt.flags)
		if got := strings.Join(rejected, " "); got != tt.rejected || !slices.Equal(ignored, rejected) {
			t.Errorf("%q: rejected %q, ignored %q, want %q", tt.flags, got, ignored, tt.rejected)
		}
		if builtIn != (len(accepted) == 0) || !builtIn && !slices.Equal(use, accepted) {
			t.Errorf("%q: uses %q, built in: %v", tt.flags, use, builtIn)
		}
		_, err := CheckByeDPIFlags(tt.flags)
		if (err != nil) != (tt.say != "") || err != nil && !strings.Contains(err.Error(), tt.say) {
			t.Errorf("%q: %v, want %q", tt.flags, err, tt.say)
		}
	}
}

// byeDPICopies are also tried with the real program, see
// TestRealByeDPICopiesItself.
var byeDPICopies = []struct {
	flags string
	group string // "" if ByeDPI does not go round in circles
}{
	{"-B1", "1"},
	{"-o1 -B1", "1"},
	{"-o1 --copy=1", "1"},
	{"-o1 --cop 01x", "1"},
	{"-o1 -UB +0x1", "1"},
	{"-B1 -At -s1", "1"},
	{"-o1 -At -B2", "2"},
	{"-o1 -UAt -d1 -B1 -B2", "2"},
	{"-o1 -i 0.0.0.0 -B1", "1"},
	{"-o1 -At -B1", ""},
	{"-o1 --auto=t -d1 -B1", ""},
	{"-o1 -An -B1 -As -B2", ""},
	{"-o1 -Bi", ""},
	{"-o1 -B5", ""},          // ByeDPI refuses a group that is not there
	{"-o1 -B", ""},           // and a missing number
	{"-n -B1 -o1", ""},       // the name of a site
	{"-# -At -B1", "1"},      // a comment, so there is one group
	{"-o1 -H x -At -B1", ""}, // not accepted, with its value
}

// Only a --copy of its own group never ends.
func TestByeDPICopiesItself(t *testing.T) {
	for _, tt := range byeDPICopies {
		_, err := CheckByeDPIFlags(tt.flags)
		_, ignored, builtIn := ChooseByeDPI(tt.flags)
		if tt.group == "" {
			if err != nil || builtIn {
				t.Errorf("%q: %v, built in: %v", tt.flags, err, builtIn)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "(--copy="+tt.group+")") {
			t.Errorf("%q: %v", tt.flags, err)
		}
		if !builtIn || !slices.Equal(ignored, strings.Fields(tt.flags)) {
			t.Errorf("%q, saved before: built in: %v, ignored %q", tt.flags, builtIn, ignored)
		}
	}
}

func TestByeDPIArgs(t *testing.T) {
	want := []string{"-i", "socks5://127.0.0.1", "-p", "20123", "-U", "-o1", "-a1"}
	if got := ByeDPIArgs(20123, false, []string{"-o1", "-a1"}); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	want = []string{"-i", "socks5://127.0.0.1", "-p", "20123", "-U", "-X", "-d1"}
	if got := ByeDPIArgs(20123, true, []string{"-d1"}); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestCheckByeDPI(t *testing.T) {
	if got, err := CheckByeDPIFlags(" -s1 \n -d1 "); got != "-s1 -d1" || err != nil {
		t.Errorf("%q, %v", got, err)
	}
	for _, flags := range []string{"-s1\x00", strings.Repeat("x", maxByeDPIFlags+1)} {
		if _, err := CheckByeDPIFlags(flags); err == nil {
			t.Errorf("%.20q is accepted", flags)
		}
	}
	// A name alone would be looked for in PATH or in the current folder.
	for _, path := range []string{"ciadpi", "ciadpi.exe", "./ciadpi", "bin/ciadpi.exe"} {
		if _, err := CheckByeDPIProgram(path); err == nil {
			t.Errorf("%s is accepted", path)
		}
	}
	path := filepath.Join(t.TempDir(), "ciadpi.exe")
	for text, want := range map[string]string{" ": "", " " + path + " ": path} {
		if got, err := CheckByeDPIProgram(text); got != want || err != nil {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
	if _, err := CheckByeDPIProgram(strings.TrimSuffix(path, ".exe") + ".bat"); (err != nil) != (runtime.GOOS == "windows") {
		t.Errorf("a .bat file: %v", err)
	}
}

// The port is the account's like those of the proxies, and stays closed after
// it is given up.
func TestByeDPIPort(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	free := func(int) error { return nil }
	one, err := s.Add("one", "", free)
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.Add("two", "", free)
	if err != nil {
		t.Fatal(err)
	}
	port, err := s.FreePort(free)
	if err == nil {
		err = s.SetByeDPI(one.ID, Options{ByeDPIPort: port})
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetByeDPI(two.ID, Options{ByeDPIPort: port}); err == nil {
		t.Error("two accounts have the same port")
	}
	if err := s.SetByeDPI(two.ID, Options{ByeDPIPort: one.SocksPort}); err == nil {
		t.Error("it has the port of a proxy")
	}
	for _, id := range []string{one.ID, two.ID} {
		if _, err := s.ChoosePorts(id, &port, nil, free); err == nil || !strings.Contains(err.Error(), "ByeDPI") {
			t.Errorf("a proxy gets the port of ByeDPI: %v", err)
		}
	}
	// Another change keeps it.
	if err := s.SetByeDPI(one.ID, Options{ByeDPIPort: port, KillSwitch: true}); err != nil {
		t.Error(err)
	}
	if len(s.Closed()) != 0 || !s.taken()[port] {
		t.Errorf("closed: %v", s.Closed())
	}
	if err := s.SetByeDPI(one.ID, Options{}); err != nil {
		t.Fatal(err)
	}
	if want := []ClosedPort{{port, one.ID}}; !slices.Equal(s.Closed(), want) {
		t.Errorf("closed: %v, want %v", s.Closed(), want)
	}
	if err := s.SetByeDPI(one.ID, Options{ByeDPIPort: port}); err == nil {
		t.Error("an old one may still listen there")
	}
}
