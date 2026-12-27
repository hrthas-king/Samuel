//go:build windows

package workbench

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/hrthas-king/Samuel/internal/winapi"
)

var (
	comdlg32        = winapi.DLL("comdlg32.dll")
	getSaveFileName = comdlg32.NewProc("GetSaveFileNameW")
	getOpenFileName = comdlg32.NewProc("GetOpenFileNameW")
)

type openFileNameW struct {
	StructSize    uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	Hook          uintptr
	TemplateName  *uint16
	PvReserved    uintptr
	DwReserved    uint32
	FlagsEx       uint32
}

func utf16Filter(pairs ...string) []uint16 {
	var out []uint16
	for _, s := range pairs {
		u, _ := syscall.UTF16FromString(s)
		out = append(out, u...)
	}
	out = append(out, 0)
	return out
}

// NativeSaveXLSX opens the native Windows Save File dialog for an .xlsx workbook.
func NativeSaveXLSX(title, suggestedName string) (string, bool, error) {
	var buf [32768]uint16
	if suggestedName != "" {
		u, _ := syscall.UTF16FromString(suggestedName)
		copy(buf[:len(buf)-1], u)
	}
	filter := utf16Filter("Excel Workbook (*.xlsx)", "*.xlsx")
	titlePtr := winapi.UTF16(title)
	defExt := winapi.UTF16("xlsx")
	ofn := openFileNameW{
		StructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		Filter:     &filter[0],
		File:       &buf[0],
		MaxFile:    uint32(len(buf)),
		Title:      titlePtr,
		DefExt:     defExt,
		Flags:      0x00000002 | 0x00000800 | 0x00000008, // OFN_OVERWRITEPROMPT | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR
	}
	r, _, _ := getSaveFileName.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false, nil
	}
	selected := strings.TrimSpace(syscall.UTF16ToString(buf[:]))
	if selected == "" {
		return "", false, nil
	}
	if !strings.EqualFold(filepath.Ext(selected), ".xlsx") {
		selected += ".xlsx"
	}
	return selected, true, nil
}

// NativeOpenJSON opens the native Windows Open File dialog for a JSON snapshot.
func NativeOpenJSON(title string) (string, bool, error) {
	var buf [32768]uint16
	filter := utf16Filter("JSON Files (*.json)", "*.json", "All Files (*.*)", "*.*")
	titlePtr := winapi.UTF16(title)
	ofn := openFileNameW{
		StructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		Filter:     &filter[0],
		File:       &buf[0],
		MaxFile:    uint32(len(buf)),
		Title:      titlePtr,
		Flags:      0x00001000 | 0x00000800 | 0x00000008, // OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR
	}
	r, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false, nil
	}
	selected := strings.TrimSpace(syscall.UTF16ToString(buf[:]))
	if selected == "" {
		return "", false, nil
	}
	return selected, true, nil
}

const SupportsNativeDialogs = true
