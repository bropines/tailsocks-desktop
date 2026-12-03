//! The ssh command that connects through an account's proxy, with
//! `tailsocks nc` as its ProxyCommand. Programs read it one after another:
//!
//! 1. the shell that the user pastes it into,
//! 2. ssh, which takes the rest of the option as it is and replaces `%h`, `%p`
//!    and `%%`,
//! 3. on macOS and Linux the user's shell (`$SHELL -c "exec ..."`). OpenSSH for
//!    Windows uses no shell: it gives the text to CreateProcess, and adds its
//!    own quotes only if the text does not begin with one (`sshconnect.c`
//!    with FORK_NOT_SUPPORTED, and `build_commandline_string` in
//!    `win32compat/misc.c`; the same in 8.1 and in the newest version).

use std::path::{Path, PathBuf};

/// The `tailsocks` program.
#[derive(Clone, Debug)]
pub struct Cli {
    pub program: PathBuf,
    /// The data folder, if it is not the user's own one.
    pub root: Option<PathBuf>,
}

impl Cli {
    /// The one next to this program.
    pub fn new(root: &Path) -> Option<Cli> {
        let name = format!("tailsocks{}", std::env::consts::EXE_SUFFIX);
        let program = std::env::current_exe().ok()?.with_file_name(name);
        let default = crate::instance::default_root().is_some_and(|default| same(&default, root));
        // ssh may start it in another folder.
        Some(Cli { program, root: if default { None } else { Some(std::path::absolute(root).ok()?) } })
    }
}

fn same(a: &Path, b: &Path) -> bool {
    let full = |path: &Path| path.canonicalize().or_else(|_| std::path::absolute(path));
    match (full(a), full(b)) {
        (Ok(a), Ok(b)) => a == b,
        _ => false,
    }
}

/// What the user pastes the command into.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Shell {
    /// sh, bash, zsh, fish and others like them.
    Sh,
    Cmd,
    Pwsh,
}

/// The value of ProxyCommand. After that word ssh takes the rest of a line in
/// its settings as it is, like the rest of the option, so it is the same there.
pub fn proxy_command(cli: &Cli, account: &str, windows: bool) -> Option<String> {
    let path = |path: &Path| {
        let text = path.to_str()?;
        if text.contains(char::is_control) || windows && text.contains('"') {
            return None;
        }
        Some(if windows { windows_quoted(text) } else { sh(text) })
    };
    let mut proxy = path(&cli.program)?;
    if let Some(root) = &cli.root {
        proxy += " --root ";
        proxy += &path(root)?;
    }
    Some(format!("{} nc {account} %h %p", proxy.replace('%', "%%")))
}

/// For ssh's own settings. `hosts` must be checked names, and may have `*`.
pub fn config(hosts: &str, proxy_command: &str) -> String {
    format!("Host {hosts}\n    ProxyCommand {proxy_command}\n")
}

/// `account` is an ID, so that another name of the account changes nothing.
/// `host` must be a checked name or address. `None` if a path cannot be
/// written as text.
pub fn command(cli: &Cli, account: &str, host: &str, shell: Shell) -> Option<String> {
    let option = format!("ProxyCommand={}", proxy_command(cli, account, shell != Shell::Sh)?);
    Some(match shell {
        Shell::Sh => format!("ssh -o {} {host}", sh(&option)),
        Shell::Cmd => format!("ssh -o {} {host}", cmd(&windows_quoted(&option))),
        // Before version 7.3 PowerShell did not escape the quotes inside an
        // argument, and now it does. This is the old way in every version.
        Shell::Pwsh => format!(
            "& {{ $PSNativeCommandArgumentPassing = 'Legacy'; ssh -o {} {host} }}",
            powershell(&windows_escaped(&option))
        ),
    })
}

/// One word. fish has escapes inside '...', and the others have none, so the
/// two characters that they do not read the same are outside.
pub fn sh(text: &str) -> String {
    if !text.is_empty() && text.chars().all(|c| c.is_ascii_alphanumeric() || "/._-".contains(c)) {
        return text.to_owned();
    }
    let mut out = String::from("'");
    for c in text.chars() {
        match c {
            '\'' | '\\' => out.extend(["'\\", c.encode_utf8(&mut [0; 4]), "'"]),
            _ => out.push(c),
        }
    }
    out + "'"
}

/// The inside of "..." for programs that read their arguments like the C
/// runtime: only before a quote, or at the end, is a backslash special.
fn windows_escaped(text: &str) -> String {
    let (mut out, mut backslashes) = (String::new(), 0);
    for c in text.chars() {
        if c == '"' {
            out += &"\\".repeat(backslashes + 1);
        }
        backslashes = if c == '\\' { backslashes + 1 } else { 0 };
        out.push(c);
    }
    out + &"\\".repeat(backslashes)
}

fn windows_quoted(text: &str) -> String {
    format!("\"{}\"", windows_escaped(text))
}

/// With a caret before each special character, cmd.exe never sees a quote, so
/// it does not matter that it reads them differently. It replaces %NAME% even
/// between quotes, but a caret makes it another name, which nobody has.
fn cmd(text: &str) -> String {
    let mut out = String::new();
    for c in text.chars() {
        if "^\"%!&|<>()".contains(c) {
            out.push('^');
        }
        out.push(c);
    }
    out
}

/// PowerShell also takes these typographic quotes for '.
fn powershell(text: &str) -> String {
    let mut out = String::from("'");
    for c in text.chars() {
        if "'\u{2018}\u{2019}\u{201a}\u{201b}".contains(c) {
            out.push(c);
        }
        out.push(c);
    }
    out + "'"
}

#[cfg(test)]
mod tests {
    use super::*;

    const ID: &str = "0123456789ab";

    fn cli(program: &str, root: &str) -> Cli {
        Cli { program: program.into(), root: (!root.is_empty()).then(|| root.into()) }
    }

    #[test]
    fn simple_paths_stay_readable() {
        let mac = cli("/Applications/TailSocks.app/Contents/MacOS/tailsocks", "");
        assert_eq!(
            command(&mac, ID, "pc.example.ts.net", Shell::Sh).unwrap(),
            "ssh -o 'ProxyCommand=/Applications/TailSocks.app/Contents/MacOS/tailsocks nc 0123456789ab %h %p' \
             pc.example.ts.net"
        );
        let windows = cli(r"C:\Program Files\TailSocks\tailsocks.exe", "");
        assert_eq!(
            command(&windows, ID, "100.64.0.1", Shell::Pwsh).unwrap(),
            r#"& { $PSNativeCommandArgumentPassing = 'Legacy'; ssh -o 'ProxyCommand=\"C:\Program Files\TailSocks\tailsocks.exe\" nc 0123456789ab %h %p' 100.64.0.1 }"#
        );
        assert_eq!(
            command(&windows, ID, "100.64.0.1", Shell::Cmd).unwrap(),
            r#"ssh -o ^"ProxyCommand=\^"C:\Program Files\TailSocks\tailsocks.exe\^" nc 0123456789ab ^%h ^%p^" 100.64.0.1"#
        );
    }

    #[test]
    fn a_path_that_cannot_be_written_gives_no_command() {
        for shell in [Shell::Sh, Shell::Cmd, Shell::Pwsh] {
            assert_eq!(command(&cli("/a\nb", ""), ID, "h", shell), None);
            assert_eq!(command(&cli("/a", "/r\rx"), ID, "h", shell), None);
        }
        assert_eq!(command(&cli("C:\\a\"b", ""), ID, "h", Shell::Cmd), None);
    }

    /// How the C runtime and Go read a command line. The program's name has
    /// no escapes.
    fn windows_args(line: &str) -> Vec<String> {
        let (mut args, mut rest) = (Vec::new(), line);
        if let Some(program) = line.strip_prefix('"') {
            let (program, after) = program.split_once('"').unwrap();
            args.push(program.to_owned());
            rest = after;
        }
        let (mut word, mut started, mut quoted, mut backslashes) = (String::new(), false, false, 0);
        for c in rest.chars() {
            match c {
                '\\' => backslashes += 1,
                '"' => {
                    word += &"\\".repeat(backslashes / 2);
                    if backslashes % 2 == 1 {
                        word.push('"')
                    } else {
                        quoted = !quoted
                    }
                    (started, backslashes) = (true, 0);
                }
                _ => {
                    word += &"\\".repeat(backslashes);
                    started |= backslashes > 0;
                    backslashes = 0;
                    if c != ' ' || quoted {
                        word.push(c);
                        started = true;
                    } else if started {
                        args.push(std::mem::take(&mut word));
                        started = false;
                    }
                }
            }
        }
        word += &"\\".repeat(backslashes);
        if started || !word.is_empty() {
            args.push(word);
        }
        args
    }

    /// How cmd.exe reads a typed line: first %NAME% without looking at quotes
    /// and carets, and an unknown name stays. Then carets outside of quotes.
    fn read_by_cmd(line: &str) -> String {
        let (mut line, mut at) = (line.to_owned(), 0);
        while let Some(start) = line[at..].find('%').map(|n| at + n) {
            let end = line[start + 1..].find('%').map(|n| start + 1 + n);
            match end.filter(|&end| line[start + 1..end] == *"PATH") {
                Some(end) => line.replace_range(start..=end, "EXPANDED"),
                None => at = start + 1,
            }
        }
        let (mut out, mut quoted, mut chars) = (String::new(), false, line.chars());
        while let Some(c) = chars.next() {
            match c {
                '^' if !quoted => out.extend(chars.next()),
                '"' => {
                    quoted = !quoted;
                    out.push(c);
                }
                _ => {
                    assert!(quoted || !"&|<>()".contains(c), "cmd.exe would act on {c:?} in {line}");
                    out.push(c);
                }
            }
        }
        out
    }

    /// How PowerShell reads the option, and makes the old kind of command
    /// line from it.
    fn read_by_powershell(line: &str) -> String {
        let quote = |c: char| "'\u{2018}\u{2019}\u{201a}\u{201b}".contains(c);
        let (_, rest) = line.split_once("ssh -o '").unwrap();
        let (mut arg, mut chars) = (String::new(), rest.chars().peekable());
        while let Some(c) = chars.next() {
            if quote(c) && chars.next_if(|&c| quote(c)).is_none() {
                break;
            }
            arg.push(c);
        }
        let after: String = chars.collect();
        let (mut quotes, mut escaped, mut wrap) = (0, false, false);
        for c in arg.chars() {
            quotes += usize::from(c == '"' && !escaped);
            wrap |= c.is_whitespace() && quotes % 2 == 0;
            escaped = c == '\\';
        }
        assert!(wrap);
        format!("ssh -o \"{arg}\"{}", after.strip_suffix(" }").unwrap())
    }

    /// What ssh makes of a ProxyCommand. It fails with an unknown `%x`.
    fn read_by_ssh(option: &str) -> String {
        let (mut out, mut chars) = (String::new(), option.strip_prefix("ProxyCommand=").unwrap().chars());
        while let Some(c) = chars.next() {
            match c {
                '%' => {
                    out += match chars.next() {
                        Some('%') => "%",
                        Some('h') => "pc.example",
                        Some('p') => "22",
                        other => panic!("ssh does not know %{other:?}"),
                    }
                }
                _ => out.push(c),
            }
        }
        out
    }

    #[test]
    fn windows_paths_survive_cmd_and_powershell() {
        for (program, root) in [
            (r"C:\TailSocks\tailsocks.exe", ""),
            (r"C:\Program Files\TailSocks\tailsocks.exe", r"D:\my data"),
            (r"C:\100%\%PATH%\tailsocks.exe", r"C:\%h %p %%"),
            (r"C:\Bob's & Tom^s (new)! $env:x `n; @{}\tailsocks.exe", r"D:\"),
            ("C:\\Программы\\ü \u{2018}x\u{2019}\\tailsocks.exe", r"\\server\a b\\"),
            (r"C:\a.exe b\tailsocks.exe", r"C:\-x"),
        ] {
            let mut expected = vec![program];
            if !root.is_empty() {
                expected.extend(["--root", root]);
            }
            expected.extend(["nc", ID, "pc.example", "22"]);
            for (shell, read) in [(Shell::Cmd, read_by_cmd as fn(&str) -> String), (Shell::Pwsh, read_by_powershell)] {
                let line = command(&cli(program, root), ID, "pc.example", shell).unwrap();
                let args = windows_args(&read(&line));
                assert_eq!((args.len(), &*args[0], &*args[1], &*args[3]), (4, "ssh", "-o", "pc.example"), "{line}");
                let proxy = read_by_ssh(&args[2]);
                assert!(proxy.starts_with('"'), "OpenSSH would add its own quotes: {proxy}");
                assert_eq!(windows_args(&proxy), expected, "{shell:?}: {line}");
            }
        }
    }

    /// The real shells, the real ssh, and a `tailsocks` that writes down its
    /// arguments. Nothing in ~/.ssh is used.
    #[cfg(unix)]
    #[test]
    fn unix_paths_survive_the_shell_and_the_real_ssh() {
        use std::os::unix::fs::PermissionsExt;
        use std::process::Command;

        if Command::new("ssh").arg("-V").output().is_err() {
            eprintln!("NOT CHECKED: there is no ssh");
            return;
        }
        let temp = std::env::temp_dir().join(format!("tailsocks-ssh-{}", std::process::id()));
        let mut shells = 0;
        for name in
            ["plain", "a b", "it's", "100% %h %PATH%", "q\"$HOME`id`\\\\x\\'", "!~*?[x]{a,b};&|<>()#", "ü Привет"]
        {
            let (dir, root) = (temp.join(name), temp.join(format!("data {name}")));
            std::fs::create_dir_all(&dir).unwrap();
            let (program, out) = (dir.join("tailsocks"), temp.join("out"));
            std::fs::write(&program, "#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" > \"$TAILSOCKS_TEST_OUT\"\n").unwrap();
            std::fs::set_permissions(&program, std::fs::Permissions::from_mode(0o700)).unwrap();
            let cli = Cli { program: program.clone(), root: Some(root.clone()) };
            let line = command(&cli, ID, "pc.example", Shell::Sh).unwrap();
            let safe = "ssh -F /dev/null -p 2222 -o UserKnownHostsFile=/dev/null -o GlobalKnownHostsFile=/dev/null \
                        -o IdentityFile=none -o IdentityAgent=none -o BatchMode=yes ";
            let line = line.replacen("ssh ", safe, 1);
            // The same from ssh's settings. Only a name in the list may match.
            let settings = temp.join("settings");
            let other = config("*.other", "/usr/bin/false %h");
            let ours = config("*.example pc.example", &proxy_command(&cli, ID, false).unwrap());
            std::fs::write(&settings, other + &ours).unwrap();
            let from_settings =
                format!("{safe}pc.example").replace("/dev/null -p", &format!("{} -p", settings.display()));
            let all = ["/bin/sh", "/bin/bash", "/bin/zsh", "/bin/dash", "/usr/bin/fish"];
            for (shell, line) in all.iter().flat_map(|shell| [(shell, &line), (shell, &from_settings)]) {
                if !Path::new(shell).exists() {
                    continue;
                }
                shells += 1;
                let _ = std::fs::remove_file(&out);
                let result = Command::new(shell)
                    .args(["-c", line])
                    .envs([
                        ("SHELL", shell.as_ref()),
                        ("ZDOTDIR", temp.as_os_str()),
                        ("TAILSOCKS_TEST_OUT", out.as_os_str()),
                    ])
                    .output()
                    .unwrap();
                let got = std::fs::read_to_string(&out)
                    .unwrap_or_else(|e| panic!("{shell}: {e}: {}\n{line}", String::from_utf8_lossy(&result.stderr)));
                let got: Vec<&str> = got.lines().collect();
                let (program, root) = (program.to_str().unwrap(), root.to_str().unwrap());
                assert_eq!(got, [program, "--root", root, "nc", ID, "pc.example", "2222"], "{shell}: {line}");
            }
        }
        std::fs::remove_dir_all(&temp).unwrap();
        assert!(shells > 0);
    }
}
