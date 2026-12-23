package main

import "errors"

var errChainSwitched = errors.New("the save chain was switched before the reply came")

// withNPCIn is withNPC for a reply asked for in chain. It reports whether that chain is still the current one, and
// runs f only then.
func withNPCIn(chain, key string, f func(n *NPC)) bool {
	npcMu.Lock()
	defer npcMu.Unlock()
	if C().SaveChain != chain {
		return false
	}
	if n := lookup(key); n != nil {
		f(n)
	}
	return true
}

// swapChainPeople gives the save chain its new name and replaces its people in one step, so that nobody sees the name
// of one chain with the people of another. Memories, observations and relations are emptied with it. The caller holds
// chainStoreLocks and has written the old chain's files.
func swapChainPeople(name string) {
	npcMu.Lock()
	defer npcMu.Unlock()
	memMu.Lock()
	relMu.Lock()
	cfgMu.Lock()
	cfg.SaveChain = name
	cfgMu.Unlock()
	memories, pending = map[string][]*Memory{}, map[string][]Observation{}
	rels = map[string]*Relation{}
	relMu.Unlock()
	memMu.Unlock()
	npcs, byEntity = map[string]*NPC{}, map[string]string{}
	openChainDir(chainDir())
	loadNPCStoreLocked()
}
