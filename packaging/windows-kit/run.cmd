@echo off
rem Run the layer's tests in the disposable test VM. The output goes to a new
rem folder next to the reports of the earlier tests.
setlocal EnableExtensions EnableDelayedExpansion
set "file=C:\ProgramData\TailSocksS2\disposable-vm.txt"
set "marker="
if exist "%file%" set /p marker=<"%file%"
if not "!marker!"=="tailsocks-s2-disposable-vm" (
  echo REFUSED: this is not the disposable test VM.
  echo %file% must hold exactly tailsocks-s2-disposable-vm
  exit /b 2
)
set "kit=%~dp0"
set "TAILSOCKS_TAILSCALED=%kit%bin\tailscaled.exe"
if not exist "!TAILSOCKS_TAILSCALED!" (
  echo FAIL: !TAILSOCKS_TAILSCALED! is missing
  exit /b 1
)
set "TAILSOCKS_CAT=%kit%bin\tailsocks-cat.exe"
set "out=%USERPROFILE%\TailSocksS2-results\layer-%RANDOM%%RANDOM%"
mkdir "!out!"
if errorlevel 1 (
  echo FAIL: cannot make !out!
  exit /b 1
)
set "failed="
rem The last list has the tests that must have passed. A filter that misses
rem one of them, or a test that was skipped or renamed, is a failure.
call :test go\internal\protocol protocol . "" "TestSchema"
call :test go\internal\account account . "" "TestSecrets TestPresets TestDamagedOpenUDP TestParseNetworks"
call :test go\internal\proc proc . "" "TestStop TestStopLeavesAnotherProcessAlone"
call :test go\internal\logfile logfile . "" "TestOwned TestReadWhileOwnerRotates"
call :test go\internal\redact redact . "" "TestKeys TestProxyPasswordInTailscaledsLog"
call :test go\internal\doctor doctor . "" "TestOtherClients TestTranslations"
call :test go\internal\update update . "" "TestOnlyGitHub TestThroughProxy"
call :test go\internal\taildrop taildrop . "" "TestReceive TestSend TestNothingIsSentTwice TestLateSendersOfOneDevice TestSenderAfterRestart"
call :test go\internal\sharedfs sharedfs . "" "TestDirServesEverythingElse TestDirNeverServesTheDataFolder TestDirNeverServesHardLinks TestLook TestDirFollowsLinks TestDirNeverFollowsLinksToTheDataFolder TestDirRace TestDirNeverFollowsJunctions TestDirOtherNames"
call :test go\internal\supervisor supervisor . "" "TestReachPolicy TestUpdateReach TestAllowEnv TestProxyAuthEnvFailsClosed TestShareFollowsTailscaled TestLaunchWithByeDPIAndKillSwitch TestShareOnlyTheStandInIsInTailscaled TestShareNeverWaitsForAFolder TestShareOffIsFinal TestShareRemoveEndsTheAccessWithoutSaving TestShareRealPathsNeedAYes TestServeCert TestManagedWipeFirst TestSetLANSleep TestLANRestarts TestLANFailedAttempt TestDriveProxyPolicyIsTheOneOfTheCore"
call :test go\internal\server server . "" "TestProtocol TestAccounts TestProxyAuth TestAllowedNetworks TestProxiesClosedToTailnet TestOpenToTailnet TestUDPRelaysClosedToTailnet TestUDPOpenToTailnet TestDriveShare TestDriveShareRestarts TestTailscaledListensOnlyHere TestLANDaemonRefuses TestConnectOnlyToItsServer TestControlProxy TestSystemControlProxy TestControlProxyProblems TestBackup TestTVSignIn TestTailcat TestTailcatServer TestTUNCommands TestPing TestNameTimes"
call :test core\net\tsdial tsdial "ExitGuard|ExitAllow|ProxyTransport|Localhost" "" "TestUserDialExitGuard TestUserDialLocalhost TestExitAllow TestExitAllowNames TestExitGuardGate TestProxyTransportFollowsExitNode"
call :test core\envknob envknob "TestEnvFile" "" "TestEnvFileOnWindows TestEnvFileIsRead"
call :test core\net\exitallow exitallow . "" "TestParse TestParseRefuses"
call :test core\net\dns\resolver resolver "ExitGuard|ExitAllow" "" "TestExitGuardUpstreams TestExitGuardStopsTheRescue TestExitAllowUpstreams"
call :test core\net\socks5 socks5 "TestUDP" "" "TestUDPStranger TestUDPGarbageTakesNoPlace TestUDPAnnouncedPort TestUDPSenderIP TestUDPSenderAsked"
call :test core\proxymap proxymap "TestPeer" "" "TestPeer"
call :test core\wgengine\netstack netstack "Loopback|PeerBehindSOCKS5UDP" "" "TestGuardLoopbackAcceptTCP TestGuardLoopbackForwardUDP TestPeerBehindSOCKS5UDP"
call :test core\net\dns dns "HostFile|OfficialHosts|OwnRules|UnreadableList|TestCleanUp" "" "TestOnlyOwnRulesChange TestUnreadableListStays TestOfficialHostsSectionStays TestCleanUpOwnRules TestCleanUpAfterCrash"
rem TestTellExitGate (patch 84) is left out: it makes a Unix socket, and on
rem Windows tailscaled connects to a pipe. TestDaemons (83) is not for Windows.
call :test core\cmd\tailscaled tailscaled "ProxyAuth|ExitGuard|TestCleanUp|StartKeepsRules|DesktopReach|NoRemoteManagement|TestUDP|ProxyUDP|RefuseOtherClients|TestExitGate|SyspolicyFile" "" "TestProxyAuth TestExitGuardAllowList TestStartKeepsRules TestDesktopReach TestNoRemoteManagement TestUDPFromPeers TestUDPDialAfterAPeer TestUDPRelays TestUDPRelaysForPeers TestProxyUDPSender TestParseTailnetReachProxyUDP TestRefuseOtherClients TestExitGate TestExitGateEndsTailscaled TestExitGateTellsLater TestSyspolicyFileOnWindows"
call :test core\feature\taildrop taildrop "TailSocks|Resume" core- "TestTailSocksShorterFile"
call :test core\ipn\ipnlocal ipnlocal "TestD8|ExitGuard|ExitPath|ExitAllow|TailnetAddr|LocalAPIOwner|PeerAPIWithoutTUN" "" "TestD8ExitGuardAtWindowsStart TestD8ExitGuardAfterWindowsClientLeaves TestExitGuardFollowsTheBackend TestExitAllowFollowsTheNetworkMap TestTailnetAddr TestParseLocalAPIOwner TestLocalAPIOwnerReplacesTheOperator TestPeerAPIWithoutTUNDoesNotListen"
call :test core\drive\driveimpl driveimpl "TestFileServerO" "" "TestFileServerOnSocket TestFileServerOfAnotherUser"
call :test core\ipn\ipnserver ipnserver "CheckOwnerBySystem|TailSocksOwner" "" "TestCheckOwnerBySystem TestTailSocksOwner"
call :test core\logpolicy logpolicy "TestOwnLog" "" "TestOwnLogRotates TestOwnLogFailure TestOwnLogLock TestOwnLogOtherFile TestOwnLogPasswords TestOwnLogOfProcess"
call :test core\control\controlhttp controlhttp "PlainHTTP" "" "TestDialPlainHTTP"
call :test core\net\dnscache dnscache "Localhost" "" "TestLocalhostIsNeverAsked TestDialLocalhost"
call :test core\control\ts2021 ts2021 "PlainHTTP|Localhost" "" "TestPlainHTTP TestPlainHTTPIsDialed TestLocalhostWithoutDNS"
call :test core\client\local local "TestSocketOf|TestConnectFor" "" "TestSocketOfAnotherUserGetsNothing TestSocketOfCurrentUserWorks TestConnectForChecksOwner"
call :test go\third_party\wf wf "TestArenaAligned|TestToFilter0UnderGC" "" "TestArenaAlignedAfterOddSizes TestToFilter0UnderGC"
call :test core\third_party\wf wf "TestArenaAligned|TestToFilter0UnderGC" core- "TestArenaAlignedAfterOddSizes TestToFilter0UnderGC"
if defined failed (
  echo FAIL:!failed!
) else (
  echo PASS
)
echo The output is in !out!
if defined failed exit /b 1
exit /b 0

rem The full path matters: Go starts no program found in the current folder.
:test
rem folder, program, which tests, a prefix for the names in the report, and
rem the tests that must have passed
set "code=1"
set "name=%~4%2"
set "must=%~5"
pushd "%kit%%1"
if not errorlevel 1 (
  echo == !name!
  "%kit%%1\%2.test.exe" -test.v -test.count=1 -test.timeout=30m -test.run "%~3" > "!out!\!name!.txt" 2>&1
  set "code=!errorlevel!"
  popd
  rem Go takes a filter that finds nothing, and a skipped test, for a
  rem success. Only the line of a whole test begins like this, and the space
  rem after the name keeps a longer name from counting.
  if not defined must (
    echo NO TEST IS NAMED THAT MUST PASS
    set "code=1"
  )
  for %%m in (!must!) do (
    findstr /b /l /c:"--- PASS: %%m " "!out!\!name!.txt" > nul
    if errorlevel 1 (
      echo NOT PASSED: %%m
      echo !name!: not passed: %%m>> "!out!\summary.txt"
      set "code=1"
    )
  )
)
echo exit code !code!
echo !name! exit code !code!>> "!out!\summary.txt"
if not "!code!"=="0" set "failed=!failed! !name!"
exit /b 0
