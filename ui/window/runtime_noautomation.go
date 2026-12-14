//go:build !js && noautomation

package window

func serveAutomation()                    {}
func restoreWindow(*Window)               {}
func registerDevelopmentWindow(*Window)   {}
func unregisterDevelopmentWindow(*Window) {}
