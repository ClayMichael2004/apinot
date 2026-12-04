//go:build !unix && !windows

package alert

func acquireStateLock(string) (func(), error) {
	return func() {}, nil
}
