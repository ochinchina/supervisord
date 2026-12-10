package process

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ochinchina/supervisord/config"
	log "github.com/sirupsen/logrus"
)

// Manager manage all the process in the supervisor
type Manager struct {
	procs          map[string]*Process
	eventListeners map[string]*Process
	lock           sync.Mutex
}

type DefStartReadyChecker struct {
	manager *Manager
	depends []string
}

func NewDefStartReadyChecker(manager *Manager, depends []string) *DefStartReadyChecker {
	return &DefStartReadyChecker{
		manager: manager,
		depends: depends,
	}
}

func (d *DefStartReadyChecker) IsReadyToStart() bool {

	for _, dep := range d.depends {

		proc := d.manager.Find(dep)
		if proc == nil {
			log.WithFields(log.Fields{"program": dep}).Error("fail to find program")
			return false
		}

		if proc.isOneShotProgram() {
			exitCode, err := proc.getExitCode()
			if err != nil || exitCode != 0 {
				log.WithFields(log.Fields{"program": proc.GetName()}).Error("one-shot program is not ready")
				return false
			}
			log.WithFields(log.Fields{"program": proc.GetName()}).Info("one-shot program is ready")

		} else if !proc.IsRunning() {
			log.WithFields(log.Fields{"program": proc.GetName()}).Error("program is not ready")
			return false
		} else {
			log.WithFields(log.Fields{"program": proc.GetName()}).Info("program is ready")
		}
	}
	return true
}

// NewManager creates new Manager object
func NewManager() *Manager {
	manager := &Manager{procs: make(map[string]*Process),
		eventListeners: make(map[string]*Process),
	}
	manager.startLivenessCheckers()
	return manager
}

// CreateProcess creates process (program or event listener) and adds to Manager object
func (pm *Manager) CreateProcess(supervisorID string, config *config.Entry) *Process {
	pm.lock.Lock()
	defer pm.lock.Unlock()
	if config.IsProgram() {
		return pm.createProgram(supervisorID, config)
	} else if config.IsEventListener() {
		return pm.createEventListener(supervisorID, config)
	} else {
		return nil
	}
}

// StartAutoStartPrograms starts all programs that set as should be autostarted
func (pm *Manager) StartAutoStartPrograms() {
	pm.ForEachProcess(func(proc *Process) {
		if proc.isAutoStart() {
			proc.Start(false)
		}
	})
}

func (pm *Manager) createProgram(supervisorID string, config *config.Entry) *Process {
	procName := config.GetProgramName()

	proc, ok := pm.procs[procName]

	if !ok {
		proc = NewProcess(supervisorID, config, NewDefStartReadyChecker(pm, config.GetStringArray("depends_on", ",")))
		pm.procs[procName] = proc
	}
	log.Info("create process:", procName)
	return proc
}

func (pm *Manager) createEventListener(supervisorID string, config *config.Entry) *Process {
	eventListenerName := config.GetEventListenerName()

	evtListener, ok := pm.eventListeners[eventListenerName]

	if !ok {
		evtListener = NewProcess(supervisorID, config, NewDefStartReadyChecker(pm, config.GetStringArray("depends_on", ",")))
		pm.eventListeners[eventListenerName] = evtListener
	}
	log.Info("create event listener:", eventListenerName)
	return evtListener
}

// Add process/eventlistener to Manager object
//
// Arguments:
// name - the name of program/eventlistener
// proc - the process to add
func (pm *Manager) Add(name string, proc *Process) {
	pm.lock.Lock()
	defer pm.lock.Unlock()
	if proc.config.IsProgram() {
		pm.procs[name] = proc
		log.Info("add process:", name)
	} else if proc.config.IsEventListener() {
		pm.eventListeners[name] = proc
		log.Info("add event listener:", name)
	}
}

// Remove program/eventlistener from Manager object
//
// Arguments:
// name - the name of program/eventlistener
//
// Return the process or nil
func (pm *Manager) Remove(name string) *Process {
	pm.lock.Lock()
	defer pm.lock.Unlock()
	if proc, ok := pm.procs[name]; ok {
		delete(pm.procs, name)
		log.Info("remove process:", name)
		return proc
	} else if eventListener, ok := pm.eventListeners[name]; ok {
		delete(pm.eventListeners, name)
		log.Info("remove event listener:", name)
		return eventListener
	}
	return nil
}

// Find process by program name. Returns process or nil if process is not listed in Manager object
func (pm *Manager) Find(name string) *Process {
	procs := pm.FindMatch(name)
	if len(procs) == 1 {
		if procs[0].GetName() == name || name == fmt.Sprintf("%s:%s", procs[0].GetGroup(), procs[0].GetName()) {
			return procs[0]
		}
	}
	return nil
}

// FindEventListener finds an event listener by name
//
// Arguments:
// name - the name of event listener
func (pm *Manager) FindEventListener(name string) *Process {
	pm.lock.Lock()
	defer pm.lock.Unlock()
	return pm.eventListeners[name]
}

// FindMatch lookup program with one of following format:
// - group:program
// - group:*
// - program
func (pm *Manager) FindMatch(name string) []*Process {
	result := make([]*Process, 0)
	groupName := ""
	programName := name
	before, after, ok := strings.Cut(name, ":")

	if ok {
		groupName = before
		programName = after
	}

	pm.ForEachProcess(func(p *Process) {
		if groupName == "" || p.GetGroup() == groupName {
			if programName == "*" || programName == p.GetName() {
				result = append(result, p)
			}
		}
	})

	if len(result) <= 0 {
		log.Info("fail to find process:", name)
	}
	return result
}

// Clear all the processes from Manager object
func (pm *Manager) Clear() {
	pm.lock.Lock()
	defer pm.lock.Unlock()
	pm.procs = make(map[string]*Process)
}

// ForEachProcess process each process in sync mode
func (pm *Manager) ForEachProcess(procFunc func(p *Process)) {
	var procs []*Process = make([]*Process, 0)
	{
		pm.lock.Lock()
		defer pm.lock.Unlock()

		procs = pm.getAllProcess()
	}
	for _, proc := range procs {
		procFunc(proc)
	}
}

// AsyncForEachProcess handle each process in async mode
// Args:
// - procFunc, the function to handle the process
// - done, signal the process is completed
// Returns: number of total processes
func (pm *Manager) AsyncForEachProcess(procFunc func(p *Process), done chan *Process) int {
	var procs []*Process = make([]*Process, 0)
	{
		pm.lock.Lock()
		defer pm.lock.Unlock()

		procs = pm.getAllProcess()
	}

	for _, proc := range procs {
		go forOneProcess(proc, procFunc, done)
	}
	return len(procs)
}

func forOneProcess(proc *Process, action func(p *Process), done chan *Process) {
	action(proc)
	done <- proc
}

func (pm *Manager) getAllProcess() []*Process {
	tmpProcs := make([]*Process, 0)
	for _, proc := range pm.procs {
		tmpProcs = append(tmpProcs, proc)
	}
	return sortProcess(tmpProcs)
}

// StopAllProcesses stop all the processes listed in Manager object
func (pm *Manager) StopAllProcesses() {
	var wg sync.WaitGroup

	pm.ForEachProcess(func(proc *Process) {
		wg.Add(1)

		go func(wg *sync.WaitGroup) {
			defer wg.Done()

			proc.Stop(true)
		}(&wg)
	})

	wg.Wait()
}

func (pm *Manager) IsAllProcessesStopped() bool {
	var procs []*Process = make([]*Process, 0)
	{
		pm.lock.Lock()
		defer pm.lock.Unlock()

		procs = pm.getAllProcess()
	}

	if len(procs) == 0 {
		return true
	}
	for _, proc := range procs {
		if proc.IsRunning() {
			return false
		}
	}
	return true
}

// AllProgramsReachMaxRetries checks if all programs have reached their maximum retry limit
func (pm *Manager) AllProgramsReachMaxRetries() bool {
	var procs []*Process = make([]*Process, 0)
	{
		pm.lock.Lock()
		defer pm.lock.Unlock()

		procs = pm.getAllProcess()
	}

	if len(procs) == 0 {
		return true
	}

	for _, proc := range procs {
		if !proc.ReachMaxRetries() {
			return false
		}
	}
	return true
}

func (pm *Manager) startLivenessCheckers() {
	go func() {
		for {
			pm.ForEachProcess(func(proc *Process) {
				proc.DoLivenessCheck()
			})
			time.Sleep(2 * time.Second)
		}
	}()
}

func sortProcess(procs []*Process) []*Process {
	progConfigs := make([]*config.Entry, 0)
	for _, proc := range procs {
		if proc.config.IsProgram() {
			progConfigs = append(progConfigs, proc.config)
		}
	}

	result := make([]*Process, 0)
	p := config.NewProcessSorter()
	for _, config := range p.SortProgram(progConfigs) {
		for _, proc := range procs {
			if proc.config == config {
				result = append(result, proc)
			}
		}
	}

	return result
}
