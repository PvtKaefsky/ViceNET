package main

func init() {
	mingleAskRe = orRussian(mingleAskRe, `пообщаешься с людьми`, "")
	sandboxAskRe = orRussian(sandboxAskRe, `займись пока своими делами`, "")
}
