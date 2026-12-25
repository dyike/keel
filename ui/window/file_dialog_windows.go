//go:build windows

package window

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32DLL                    = windows.NewLazySystemDLL("ole32.dll")
	shell32DLL                  = windows.NewLazySystemDLL("shell32.dll")
	procCoInitializeEx          = ole32DLL.NewProc("CoInitializeEx")
	procCoUninitialize          = ole32DLL.NewProc("CoUninitialize")
	procCoCreateInstance        = ole32DLL.NewProc("CoCreateInstance")
	procCoTaskMemFree           = ole32DLL.NewProc("CoTaskMemFree")
	procSHCreateItemFromParsing = shell32DLL.NewProc("SHCreateItemFromParsingName")
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOLE1DDE    = 0x4
	clsctxInprocServer      = 0x1

	fosPickFolders      = 0x00000020
	fosForceFileSystem  = 0x00000040
	fosAllowMultiSelect = 0x00000200
	fosNoChangeDir      = 0x00000008

	sigdnFileSysPath = 0x80058000

	hrCancelled = 0x800704C7
)

var (
	clsidFileOpenDialog = windows.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidFileOpenDialog   = windows.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidShellItem        = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

type comdlgFilterSpec struct {
	Name *uint16
	Spec *uint16
}

type iFileOpenDialog struct {
	vtbl *iFileOpenDialogVtbl
}

// IFileOpenDialog inherits IUnknown (3) -> IModalWindow (1) -> IFileDialog (23) -> IFileOpenDialog (2).
type iFileOpenDialogVtbl struct {
	QueryInterface      uintptr
	AddRef              uintptr
	Release             uintptr
	Show                uintptr
	SetFileTypes        uintptr
	SetFileTypeIndex    uintptr
	GetFileTypeIndex    uintptr
	Advise              uintptr
	Unadvise            uintptr
	SetOptions          uintptr
	GetOptions          uintptr
	SetDefaultFolder    uintptr
	SetFolder           uintptr
	GetFolder           uintptr
	GetCurrentSelection uintptr
	SetFileName         uintptr
	GetFileName         uintptr
	SetTitle            uintptr
	SetOkButtonLabel    uintptr
	SetFileNameLabel    uintptr
	GetResult           uintptr
	AddPlace            uintptr
	SetDefaultExtension uintptr
	Close               uintptr
	SetClientGuid       uintptr
	ClearClientData     uintptr
	SetFilter           uintptr
	GetResults          uintptr
	GetSelectedItems    uintptr
}

type iShellItemArray struct {
	vtbl *iShellItemArrayVtbl
}

type iShellItemArrayVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	BindToHandler  uintptr
	GetPropertyStr uintptr
	GetPropertyDes uintptr
	GetAttributes  uintptr
	GetCount       uintptr
	GetItemAt      uintptr
	EnumItems      uintptr
}

type iShellItem struct {
	vtbl *iShellItemVtbl
}

type iShellItemVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	BindToHandler  uintptr
	GetParent      uintptr
	GetDisplayName uintptr
	GetAttributes  uintptr
	Compare        uintptr
}

func chooseFiles(options FileDialogOptions, done func(FileDialogResult)) {
	go func() {
		done(chooseFilesWindows(options))
	}()
}

func chooseFilesWindows(options FileDialogOptions) FileDialogResult {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE)
	// S_OK (0) or S_FALSE (1) means we must balance with CoUninitialize.
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}

	var dialog *iFileOpenDialog
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidFileOpenDialog)),
		uintptr(unsafe.Pointer(&dialog)),
	)
	if int32(hr) < 0 || dialog == nil {
		return FileDialogResult{Err: fmt.Errorf("window: CoCreateInstance(FileOpenDialog) failed: 0x%08x", uint32(hr))}
	}
	defer syscall.SyscallN(dialog.vtbl.Release, uintptr(unsafe.Pointer(dialog)))

	var flags uint32
	hr, _, _ = syscall.SyscallN(dialog.vtbl.GetOptions, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&flags)))
	if int32(hr) < 0 {
		return FileDialogResult{Err: fmt.Errorf("window: GetOptions failed: 0x%08x", uint32(hr))}
	}
	flags |= fosForceFileSystem | fosNoChangeDir
	if options.Directory {
		flags |= fosPickFolders
	}
	if options.Multiple {
		flags |= fosAllowMultiSelect
	}
	hr, _, _ = syscall.SyscallN(dialog.vtbl.SetOptions, uintptr(unsafe.Pointer(dialog)), uintptr(flags))
	if int32(hr) < 0 {
		return FileDialogResult{Err: fmt.Errorf("window: SetOptions failed: 0x%08x", uint32(hr))}
	}

	if title := strings.TrimSpace(options.Title); title != "" {
		if titlePtr, err := windows.UTF16PtrFromString(title); err == nil {
			_, _, _ = syscall.SyscallN(dialog.vtbl.SetTitle, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(titlePtr)))
		}
	}

	if dir := strings.TrimSpace(options.DefaultDirectory); dir != "" {
		if dirPtr, err := windows.UTF16PtrFromString(filepath.Clean(dir)); err == nil {
			var folder *iShellItem
			r, _, _ := procSHCreateItemFromParsing.Call(
				uintptr(unsafe.Pointer(dirPtr)),
				0,
				uintptr(unsafe.Pointer(&iidShellItem)),
				uintptr(unsafe.Pointer(&folder)),
			)
			if int32(r) >= 0 && folder != nil {
				_, _, _ = syscall.SyscallN(dialog.vtbl.SetFolder, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(folder)))
				_, _, _ = syscall.SyscallN(folder.vtbl.Release, uintptr(unsafe.Pointer(folder)))
			}
		}
	}

	if !options.Directory && len(options.Filters) > 0 {
		var specs []comdlgFilterSpec
		var keep []*uint16
		for _, f := range options.Filters {
			exts := normalizeFileExtensions(f.Extensions)
			if len(exts) == 0 {
				continue
			}
			globs := make([]string, 0, len(exts))
			for _, ext := range exts {
				globs = append(globs, "*."+ext)
			}
			name := strings.TrimSpace(f.Name)
			if name == "" {
				name = strings.Join(exts, ", ")
			}
			namePtr, err1 := windows.UTF16PtrFromString(name)
			specPtr, err2 := windows.UTF16PtrFromString(strings.Join(globs, ";"))
			if err1 == nil && err2 == nil {
				keep = append(keep, namePtr, specPtr)
				specs = append(specs, comdlgFilterSpec{Name: namePtr, Spec: specPtr})
			}
		}
		if len(specs) > 0 {
			_, _, _ = syscall.SyscallN(dialog.vtbl.SetFileTypes, uintptr(unsafe.Pointer(dialog)), uintptr(len(specs)), uintptr(unsafe.Pointer(&specs[0])))
		}
		runtime.KeepAlive(keep)
		runtime.KeepAlive(specs)
	}

	hr, _, _ = syscall.SyscallN(dialog.vtbl.Show, uintptr(unsafe.Pointer(dialog)), 0)
	if uint32(hr) == hrCancelled {
		return FileDialogResult{}
	}
	if int32(hr) < 0 {
		return FileDialogResult{Err: fmt.Errorf("window: file dialog Show failed: 0x%08x", uint32(hr))}
	}

	var items *iShellItemArray
	hr, _, _ = syscall.SyscallN(dialog.vtbl.GetResults, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&items)))
	if int32(hr) < 0 || items == nil {
		return FileDialogResult{Err: fmt.Errorf("window: GetResults failed: 0x%08x", uint32(hr))}
	}
	defer syscall.SyscallN(items.vtbl.Release, uintptr(unsafe.Pointer(items)))

	var count uint32
	hr, _, _ = syscall.SyscallN(items.vtbl.GetCount, uintptr(unsafe.Pointer(items)), uintptr(unsafe.Pointer(&count)))
	if int32(hr) < 0 {
		return FileDialogResult{Err: fmt.Errorf("window: GetCount failed: 0x%08x", uint32(hr))}
	}

	paths := make([]string, 0, count)
	for i := uint32(0); i < count; i++ {
		var item *iShellItem
		hr, _, _ = syscall.SyscallN(items.vtbl.GetItemAt, uintptr(unsafe.Pointer(items)), uintptr(i), uintptr(unsafe.Pointer(&item)))
		if int32(hr) < 0 || item == nil {
			continue
		}
		var rawPath *uint16
		hr, _, _ = syscall.SyscallN(item.vtbl.GetDisplayName, uintptr(unsafe.Pointer(item)), sigdnFileSysPath, uintptr(unsafe.Pointer(&rawPath)))
		_, _, _ = syscall.SyscallN(item.vtbl.Release, uintptr(unsafe.Pointer(item)))
		if int32(hr) >= 0 && rawPath != nil {
			if p := windows.UTF16PtrToString(rawPath); p != "" {
				paths = append(paths, p)
			}
			_, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(rawPath)))
		}
	}
	return FileDialogResult{Paths: paths}
}
