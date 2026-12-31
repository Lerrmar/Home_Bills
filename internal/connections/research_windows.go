package connections

import (
	"context"
	"encoding/binary"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/Lerrmar/Home_Bills/internal/research"
	"golang.org/x/sys/windows"
)

type researchFields struct {
	researchMu sync.Mutex
	research   *researchSession
	diagnostic string
}
type ResearchState struct {
	Phase      string `json:"phase"`
	Provider   string `json:"provider"`
	Count      int    `json:"count"`
	Message    string `json:"message"`
	Diagnostic string `json:"diagnostic"`
}
type researchSession struct {
	phase, provider, message string
	recorder                 *research.Recorder
	client                   *research.Client
	process                  *researchProcess
	unlock                   func()
	cancel                   context.CancelFunc
	captureDone              chan error
	expires                  time.Time
	previewed                bool
	report                   string
}

type researchProcess struct {
	job, process windows.Handle
	pid          uint32
}

func startResearchProcess(exe, profile, portal string) (*researchProcess, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	args := []string{exe, "--user-data-dir=" + profile, "--remote-debugging-port=0", "--remote-debugging-address=127.0.0.1", "--disable-background-mode", "--new-window", portal}
	app, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	cmd, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	si := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var pi windows.ProcessInformation
	if err = windows.CreateProcess(app, cmd, nil, nil, false, windows.CREATE_SUSPENDED, nil, nil, &si, &pi); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	defer windows.CloseHandle(pi.Thread)
	if err = windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		// Only the newly-created suspended process, never an existing Edge instance.
		_ = windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		windows.CloseHandle(job)
		return nil, err
	}
	if _, err = windows.ResumeThread(pi.Thread); err != nil {
		windows.CloseHandle(job)
		windows.CloseHandle(pi.Process)
		return nil, err
	}
	return &researchProcess{job: job, process: pi.Process, pid: pi.ProcessId}, nil
}

var kernel = windows.NewLazySystemDLL("kernel32.dll")
var queryJob = kernel.NewProc("QueryInformationJobObject")
var inJob = kernel.NewProc("IsProcessInJob")

func (p *researchProcess) alive() bool {
	if p == nil {
		return false
	}
	var info struct {
		Times                             [4]int64
		Faults, Total, Active, Terminated uint32
	}
	ok, _, _ := queryJob.Call(uintptr(p.job), 1, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	return ok != 0 && info.Active > 0
}
func (p *researchProcess) owns(pid uint32) bool {
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var yes uint32
	ok, _, _ := inJob.Call(uintptr(h), uintptr(p.job), uintptr(unsafe.Pointer(&yes)))
	return ok != 0 && yes != 0
}
func (p *researchProcess) close() {
	if p == nil {
		return
	}
	// Browser.close is attempted by caller first. The job bounds only this launched tree;
	// the last handle also closes it if Home Bills crashes or exits.
	_, _ = windows.WaitForSingleObject(p.process, 2500)
	_ = windows.CloseHandle(p.job)
	_ = windows.CloseHandle(p.process)
}

var getTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

func listenerTable(family uint32) ([]byte, error) {
	var size uint32
	// TCP_TABLE_OWNER_PID_LISTENER = 3. No socket or process information is exported.
	ret, _, _ := getTCPTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, uintptr(family), 3, 0)
	if ret != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || size < 4 || size > 16<<20 {
		return nil, errors.New("TCP table unavailable")
	}
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, size)
		ret, _, _ := getTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(family), 3, 0)
		if ret == 0 && size <= uint32(len(buf)) {
			return buf[:size], nil
		}
		if ret != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || size > 16<<20 || size < 4 {
			break
		}
	}
	return nil, errors.New("TCP table unavailable")
}
func verifyListener(port uint16, pid uint32) bool {
	ok, _ := verifyListenerOwner(port, func(p uint32) bool { return p == pid })
	return ok
}
func verifyListenerOwner(port uint16, owns func(uint32) bool) (bool, string) {
	found := false
	for _, family := range []uint32{windows.AF_INET, windows.AF_INET6} {
		data, err := listenerTable(family)
		if err != nil {
			return false, "tcp_table_unavailable"
		}
		count := int(binary.LittleEndian.Uint32(data[:4]))
		stride, portOffset, pidOffset := 24, 8, 20
		if family == windows.AF_INET6 {
			stride, portOffset, pidOffset = 56, 20, 52
		}
		if count > (len(data)-4)/stride {
			return false, "tcp_table_invalid"
		}
		for i := 0; i < count; i++ {
			row := data[4+i*stride : 4+(i+1)*stride]
			if binary.BigEndian.Uint16(row[portOffset:portOffset+2]) != port {
				continue
			}
			if !owns(binary.LittleEndian.Uint32(row[pidOffset : pidOffset+4])) {
				return false, "foreign_owner"
			}
			if family == windows.AF_INET {
				if row[4] != 127 || row[5] != 0 || row[6] != 0 || row[7] != 1 {
					return false, "not_loopback"
				}
				found = true
			} else {
				for j := 0; j < 15; j++ {
					if row[j] != 0 {
						return false, "not_loopback"
					}
				}
				if row[15] != 1 {
					return false, "not_loopback"
				}
			}
		}
	}
	if found {
		return true, "verified"
	}
	return false, "listener_missing"
}
func waitEndpoint(profile string, p *researchProcess) (string, error) {
	path := filepath.Join(profile, "DevToolsActivePort")
	limit := time.Now().Add(30 * time.Second)
	reason := "marker_missing"
	for time.Now().Before(limit) && p.alive() {
		if err := (windowsPlatform{}).checkPath(path); err == nil {
			info, e := os.Stat(path)
			if e == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= 256 {
				bytes, e := os.ReadFile(path)
				if e == nil {
					endpoint, e := research.Endpoint(string(bytes))
					if e == nil {
						if ok, why := p.verify(endpoint); ok {
							return endpoint, nil
						} else {
							reason = why
						}
					} else {
						reason = "marker_incomplete"
					}
				}
			}
		} else if !os.IsNotExist(err) {
			return "", errors.New("marker_unsafe")
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !p.alive() {
		reason = "process_exited"
	}
	return "", errors.New(reason)
}
func (p *researchProcess) verify(endpoint string) (bool, string) {
	u, e := url.Parse(endpoint)
	if e != nil {
		return false, "marker_invalid"
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil {
		return false, "marker_invalid"
	}
	return verifyListenerOwner(uint16(port), p.owns)
}
func researchHosts(code string) []string {
	// No wildcards: Resident ID is known to redirect between these two official origins.
	switch code {
	case "residentid":
		return []string{"my.residentid.ru", "residentid.ru"}
	case "epd47":
		return []string{"lk.epd47.ru"}
	case "rtk":
		return []string{"lk.rtk.spb.ru"}
	case "rks":
		return []string{"lk.rks-energo.ru"}
	}
	return nil
}
func (m *Manager) StartResearch(code string) error {
	m.researchMu.Lock()
	defer m.researchMu.Unlock()
	if m.research != nil && (m.research.phase == "ready" || m.research.phase == "recording") {
		return errors.New("Сначала завершите текущее исследование.")
	}
	m.diagnostic = "checking"
	p, err := find(code)
	if err != nil {
		return err
	}
	running, err := edgeRunning()
	if err != nil || running {
		return errors.New("Закройте все окна и фоновые процессы Edge штатно, затем повторите.")
	}
	// Reserve the existing protected profile across the entire research lifetime.
	m.mu.Lock()
	if m.root == "" || !filepath.IsAbs(m.root) || m.platform.protectDir(m.root) != nil {
		m.mu.Unlock()
		return errors.New("Папка профилей недоступна.")
	}
	unlock, err := m.platform.lock(m.root)
	m.mu.Unlock()
	if err != nil {
		return errors.New("Профили заняты.")
	}
	release := true
	defer func() {
		if release {
			unlock()
		}
	}()
	s, err := m.read(p)
	if err != nil || !s.ProfileExists || s.LastOpened == "" {
		return errors.New("Сначала войдите в кабинет в обычном режиме.")
	}
	exe, err := m.platform.browser()
	if err != nil {
		return err
	}
	dir, profile, _ := m.paths(p)
	for _, path := range []string{dir, profile} {
		if m.platform.protectDir(path) != nil {
			return errors.New("Не удалось проверить защиту профиля.")
		}
	}
	// A stale marker is not a trusted endpoint. Remove only this known regular file.
	marker := filepath.Join(profile, "DevToolsActivePort")
	if err = m.platform.checkPath(marker); err == nil {
		info, e := os.Stat(marker)
		if e != nil || !info.Mode().IsRegular() || os.Remove(marker) != nil {
			return errors.New("Не удалось удалить старый маркер CDP.")
		}
	} else if !os.IsNotExist(err) {
		return errors.New("Небезопасный маркер CDP.")
	}
	if running, err = edgeRunning(); err != nil || running {
		return errors.New("Edge уже запущен. Закройте его и повторите.")
	}
	process, err := startResearchProcess(exe, profile, p.URL)
	if err != nil {
		m.diagnostic = "launch_failed"
		return errors.New("Не удалось запустить изолированный режим исследования.")
	}
	endpoint, err := waitEndpoint(profile, process)
	if err != nil {
		m.diagnostic = err.Error()
		process.close()
		return errors.New("Не удалось проверить локальный CDP-порт Edge. Исследование отменено.")
	}
	var client *research.Client
	for attempt := 0; attempt < 3; attempt++ {
		if ok, why := process.verify(endpoint); !ok {
			m.diagnostic = why
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		client, err = research.Connect(ctx, endpoint)
		cancel()
		if err == nil {
			if ok, why := process.verify(endpoint); ok {
				m.diagnostic = "verified"
				break
			} else {
				m.diagnostic = why
				client.Close()
				client = nil
				break
			}
		}
		m.diagnostic = "handshake_failed"
		time.Sleep(250 * time.Millisecond)
	}
	if client == nil {
		process.close()
		return errors.New("Не удалось подключиться к локальному CDP.")
	}

	rs := &researchSession{phase: "ready", provider: code, recorder: research.NewRecorder(code), client: client, process: process, unlock: unlock, expires: time.Now().Add(5 * time.Minute)}
	m.research = rs
	release = false
	go m.monitorResearch(rs)
	return nil
}
func (m *Manager) BeginResearchCapture() error {
	m.researchMu.Lock()
	defer m.researchMu.Unlock()
	s := m.research
	if s == nil || s.phase != "ready" {
		return errors.New("Сначала откройте режим исследования.")
	}
	if !s.process.alive() {
		m.finishResearch(s, "error", "Edge закрыт.")
		return errors.New("Edge закрыт.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	s.cancel = cancel
	s.captureDone = make(chan error, 1)
	s.phase = "recording"
	s.expires = time.Now().Add(15 * time.Minute)
	go func() { s.captureDone <- s.client.Capture(ctx, researchHosts(s.provider), s.recorder) }()
	return nil
}
func (m *Manager) monitorResearch(s *researchSession) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for range ticker.C {
		m.researchMu.Lock()
		if m.research != s || s.phase != "ready" && s.phase != "recording" {
			m.researchMu.Unlock()
			return
		}
		if !s.process.alive() {
			m.finishResearch(s, "stopped", "Окно Edge закрыто. Запись завершена.")
			m.researchMu.Unlock()
			return
		}
		if time.Now().After(s.expires) {
			m.finishResearch(s, "stopped", "Достигнут лимит времени. Запись завершена.")
			m.researchMu.Unlock()
			return
		}
		if s.captureDone != nil {
			select {
			case e := <-s.captureDone:
				s.captureDone = nil
				if e != nil {
					m.diagnostic = "capture_interrupted"
					m.finishResearch(s, "error", "CDP прервал запись. Доступен частичный отчёт.")
				} else {
					m.finishResearch(s, "stopped", "Запись завершена.")
				}
				m.researchMu.Unlock()
				return
			default:
			}
		}
		m.researchMu.Unlock()
	}
}

// finishResearch is called under researchMu, never by the CDP reader.
func (m *Manager) finishResearch(s *researchSession, phase, message string) {
	if s.phase != "ready" && s.phase != "recording" {
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.captureDone != nil {
		select {
		case <-s.captureDone:
		case <-time.After(5 * time.Second):
		}
	}
	s.client.CloseBrowser()
	s.process.close()
	s.unlock()
	s.phase = phase
	s.message = message
	s.previewed = false
	s.report = s.recorder.JSON()
}
func (m *Manager) StopResearch() error {
	m.researchMu.Lock()
	defer m.researchMu.Unlock()
	if s := m.research; s != nil {
		m.finishResearch(s, "stopped", "Запись завершена.")
	}
	return nil
}
func (m *Manager) ResearchStatus() ResearchState {
	m.researchMu.Lock()
	defer m.researchMu.Unlock()
	if s := m.research; s != nil {
		return ResearchState{Phase: s.phase, Provider: s.provider, Count: s.recorder.Count(), Message: s.message, Diagnostic: m.diagnostic}
	}
	return ResearchState{Phase: "idle", Diagnostic: m.diagnostic}
}
func (m *Manager) PreviewResearch() (string, error) {
	m.researchMu.Lock()
	defer m.researchMu.Unlock()
	s := m.research
	if s == nil || s.phase != "stopped" && s.phase != "error" {
		return "", errors.New("Сначала завершите запись.")
	}
	s.previewed = true
	return s.report, nil
}
func (m *Manager) ResearchExportData() (string, error) {
	m.researchMu.Lock()
	defer m.researchMu.Unlock()
	s := m.research
	if s == nil || !s.previewed || s.phase != "stopped" && s.phase != "error" {
		return "", errors.New("Сначала просмотрите завершённый отчёт.")
	}
	return s.report, nil
}

func (m *Manager) ResearchCandidates() []research.Candidate {
	m.researchMu.Lock()
	defer m.researchMu.Unlock()
	if s := m.research; s != nil && s.phase == "recording" {
		return s.recorder.Candidates()
	}
	return []research.Candidate{}
}
func (m *Manager) ResearchGuide(page, visit int, selector, label string) error {
	m.researchMu.Lock()
	defer m.researchMu.Unlock()
	s := m.research
	if s == nil || s.phase != "recording" {
		return errors.New("Запись не активна.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.client.Guide(ctx, research.Candidate{Page: page, Visit: visit, Selector: selector, Label: label})
}
