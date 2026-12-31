package connections

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type windowsPlatform struct{}

func NewWindowsManager() *Manager {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || dir == "" {
		return newManager("", windowsPlatform{})
	}
	return newManager(filepath.Join(dir, "HomeBills.BrowserProfiles"), windowsPlatform{})
}
func (windowsPlatform) checkPath(path string) error {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	attr, err := windows.GetFileAttributes(ptr)
	if err != nil {
		return &os.PathError{Op: "attributes", Path: path, Err: err}
	}
	if attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("reparse point")
	}
	return nil
}
func (w windowsPlatform) protectDir(path string) error {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err = w.checkPath(path); os.IsNotExist(err) {
		sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
		if err = windows.CreateDirectory(ptr, &sa); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return err
		}
	} else if err != nil {
		return err
	}
	if err = w.checkPath(path); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("not a directory")
	}
	// Check rather than recursively rewriting ACLs on an active Edge profile.
	actual, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	control, _, err := actual.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return errors.New("profile ACL is not protected")
	}
	// Ignore auto-inheritance control bits, but require the exact two inheritable ACEs.
	want, got := sd.String(), actual.String()
	i, j := strings.Index(want, "("), strings.Index(got, "(")
	if i < 0 || j < 0 || want[i:] != got[j:] {
		return errors.New("unexpected profile ACL")
	}
	return nil
}
func (w windowsPlatform) lock(root string) (func(), error) {
	path := filepath.Join(root, "manager.lock")
	if err := w.checkPath(path); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(h, &info); err != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(h)
		return nil, errors.New("invalid lock")
	}
	return func() { windows.CloseHandle(h) }, nil
}
func edgePolicy() error {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			k, err := registry.OpenKey(root, `SOFTWARE\Policies\Microsoft\Edge`, registry.QUERY_VALUE|view)
			if errors.Is(err, registry.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			_, _, err = k.GetValue("UserDataDir", nil)
			k.Close()
			if !errors.Is(err, registry.ErrNotExist) {
				return errors.New("policy may override profile")
			}
		}
	}
	return nil
}
func (windowsPlatform) browser() (string, error) {
	if err := edgePolicy(); err != nil {
		return "", errors.New("Политика Edge может переопределять папку профиля. Запуск отменён.")
	}
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_ProgramFiles} {
		dir, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			continue
		}
		path := filepath.Join(dir, "Microsoft", "Edge", "Application", "msedge.exe")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, nil
		}
	}
	return "", errors.New("Microsoft Edge не найден. Установите штатный браузер Edge; импорт PDF остаётся доступен.")
}
func (windowsPlatform) launch(exe, profile, url string) error {
	cmd := exec.Command(exe, edgeArgs(profile, url)...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
func edgeRunning() (bool, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(snap)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	err = windows.Process32First(snap, &entry)
	for err == nil {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "msedge.exe") {
			return true, nil
		}
		err = windows.Process32Next(snap, &entry)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return false, err
	}
	return false, nil
}
func (w windowsPlatform) removeProfile(path string) error {
	running, err := edgeRunning()
	if err != nil || running {
		return errors.New("Закройте все окна и фоновые процессы Microsoft Edge обычным способом, затем повторите.")
	}
	// Never follow or remove through junctions/symlinks, including browser-created ones.
	if err = filepath.WalkDir(path, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		return w.checkPath(p)
	}); err != nil {
		return errors.New("Путь профиля содержит недоступные или перенаправленные файлы. Удаление отменено.")
	}
	if err = os.RemoveAll(path); err != nil {
		return errors.New("Не удалось полностью удалить профиль. Закройте Edge и повторите.")
	}
	return nil
}
