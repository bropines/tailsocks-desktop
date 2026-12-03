package admin

func newSystemStore() passwordStore { return linuxStore{run: runStoreCommand} }
