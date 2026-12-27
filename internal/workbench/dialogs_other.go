//go:build darwin

package workbench

const SupportsNativeDialogs = false

func NativeSaveXLSX(_, _ string) (string, bool, error) {
	return "", false, nil
}

func NativeOpenJSON(_ string) (string, bool, error) {
	return "", false, nil
}
