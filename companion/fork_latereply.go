package main

import "errors"

var errChainSwitched = errors.New("the save chain was switched before the reply came")
