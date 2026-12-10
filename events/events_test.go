package events

import (
	"bufio"
	"container/list"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestEventListenerStopUnblocksWait verifies that stop() wakes a goroutine
// that is blocked inside getFirstEvent(). Previously unregistering a listener
// whose process had already sent READY would leave the goroutine stuck forever.
func TestEventListenerStopUnblocksWait(t *testing.T) {
	el := &EventListener{
		cond:       sync.NewCond(new(sync.Mutex)),
		events:     list.New(),
		bufferSize: 10,
	}

	done := make(chan struct{})
	go func() {
		el.getFirstEvent()
		close(done)
	}()

	// Give the goroutine time to enter cond.Wait().
	time.Sleep(20 * time.Millisecond)

	el.stop()

	select {
	case <-done:
		// success — goroutine exited promptly
	case <-time.After(time.Second):
		t.Error("getFirstEvent() did not return after stop()")
	}
}

// TestEventListenerUnregisterStops verifies that UnregisterEventListener
// causes the listener's goroutine to exit.
func TestEventListenerUnregisterStops(t *testing.T) {
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()

	listener := NewEventListener("pool-unreg-test", "supervisor", r2, w1, 10)
	eventListenerManager.registerEventListener("pool-unreg-test",
		[]string{"REMOTE_COMMUNICATION"}, listener)

	// Send READY so the goroutine moves past waitForReady into getFirstEvent.
	w2.Write([]byte("READY\n"))
	time.Sleep(20 * time.Millisecond)

	// Unregister calls stop() internally.
	eventListenerManager.unregisterEventListener("pool-unreg-test")

	// Verify the stopped flag is set (stop() was called).
	listener.cond.L.Lock()
	stopped := listener.stopped
	listener.cond.L.Unlock()
	if !stopped {
		t.Error("listener.stopped should be true after unregister")
	}

	w1.Close()
	w2.Close()
	r1.Close()
	r2.Close()
}

// TestEventListenerManagerConcurrentAccess registers, unregisters and emits
// from several goroutines at once, as happens when an event listener program
// restarts while processes keep emitting events. Run it with -race: the
// listener tables must be safe to use concurrently.
func TestEventListenerManagerConcurrentAccess(t *testing.T) {
	const (
		listeners = 4
		emitters  = 4
		rounds    = 200
	)
	em := NewEventListenerManager()
	start := make(chan struct{})
	var wg sync.WaitGroup

	for i := 0; i < listeners; i++ {
		name := fmt.Sprintf("pool-concurrent-%d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for r := 0; r < rounds; r++ {
				// An empty stdin makes the listener's goroutine exit at once;
				// the buffer is large enough that no event is dropped.
				l := NewEventListener(name, "supervisor", strings.NewReader(""), io.Discard, emitters*rounds)
				em.registerEventListener(name, []string{"REMOTE_COMMUNICATION"}, l)
				if got := em.unregisterEventListener(name); got != l {
					t.Errorf("%s: unregister returned %p, want %p", name, got, l)
					return
				}
			}
		}()
	}
	for i := 0; i < emitters; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for r := 0; r < rounds; r++ {
				em.EmitEvent(NewRemoteCommunicationEvent("type-1", "concurrent"))
			}
		}()
	}

	close(start)
	wg.Wait()

	for i := 0; i < listeners; i++ {
		name := fmt.Sprintf("pool-concurrent-%d", i)
		if l := em.unregisterEventListener(name); l != nil {
			t.Errorf("%s is still registered", name)
		}
	}
}

func TestEventSerial(t *testing.T) {
	v1 := nextEventSerial()
	v2 := nextEventSerial()
	if v2 < v1 {
		t.Error("Fail to get next serial")
	}
}

func TestEventPoolSerial(t *testing.T) {
	val := eventPoolSerial.nextSerial("test1")
	if val != 1 {
		t.Error("Fail to get next serial")
	}

	val = eventPoolSerial.nextSerial("test1")
	if val != 2 {
		t.Error("Fail to get next serial")
	}

	val = eventPoolSerial.nextSerial("test2")
	if val != 1 {
		t.Error("Fail to get next serial")
	}

}

func readEvent(reader *bufio.Reader) (string, string) {
	header, err := reader.ReadString('\n')
	if err != nil {
		return "", ""
	}
	tmp := strings.Split(header[0:len(header)-1], ":")
	len, _ := strconv.Atoi(tmp[len(tmp)-1])
	b := make([]byte, len)
	io.ReadFull(reader, b)
	return header, string(b)
}

func TestEventListener(t *testing.T) {
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()
	reader := bufio.NewReader(r1)

	listener := NewEventListener("pool-1",
		"supervisor",
		r2,
		w1,
		10)
	eventListenerManager.registerEventListener("pool-1",
		[]string{"REMOTE_COMMUNICATION"},
		listener)
	EmitEvent(NewRemoteCommunicationEvent("type-1", "this is a remote communication event test"))
	fmt.Printf("start to write READY\n")
	w2.Write([]byte("READY\n"))
	_, body := readEvent(reader)
	if body != "type:type-1\nthis is a remote communication event test" {
		t.Error("The body is not expect")
	}
	w2.Write([]byte("RESULT 4\nFAIL"))
	w2.Write([]byte("READY\n"))
	_, body = readEvent(reader)
	if body != "type:type-1\nthis is a remote communication event test" {
		t.Error("The body is not expect")
	}
	w2.Write([]byte("RESULT 2\nOK"))
	time.Sleep(2 * time.Second)
	w2.Close()
	r2.Close()
	r1.Close()
	w1.Close()

	eventListenerManager.unregisterEventListener("pool-1")
}

func TestProcCommEventCapture(t *testing.T) {
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()
	reader := bufio.NewReader(r1)

	captureReader, captureWriter := io.Pipe()
	eventCapture := NewProcCommEventCapture(captureReader,
		10240,
		"PROCESS_COMMUNICATION_STDOUT",
		"proc-1",
		"group-1")
	eventCapture.SetPid(99)
	listener := NewEventListener("pool-1",
		"supervisor",
		r2,
		w1,
		10)
	eventListenerManager.registerEventListener("pool-1",
		[]string{"PROCESS_COMMUNICATION"},
		listener)
	w2.Write([]byte("READY\n"))
	captureWriter.Write([]byte(`this is unuseful information, seems it is very 
	long and not useful, just used for testing purpose.
	let's input more unuseful information, ok.....
	haha...<!--XSUPERVISOR:BEGIN-->this is a proc event test<!--XSUPERVISOR:END--> also
	add some other unuseful`))
	_, body := readEvent(reader)
	expectBody := "processname:proc-1 groupname:group-1 pid:99\nthis is a proc event test"
	if body != expectBody {
		t.Error("Fail to get the process communication event")
	}
	// Stop the capture goroutine and drop the listener so neither outlives the test.
	captureWriter.Close()
	eventListenerManager.unregisterEventListener("pool-1")
	w2.Close()
	r2.Close()
	r1.Close()
	w1.Close()
}

func TestProcessStartingEvent(t *testing.T) {
	event := CreateProcessStartingEvent("proc-1", "group-1", "STOPPED", 0)
	if event.GetType() != "PROCESS_STATE_STARTING" {
		t.Error("Fail to creating the process starting event")
	}
	fmt.Printf( "%s\n", event.GetBody() )
	if event.GetBody() != "processname:proc-1 groupname:group-1 from_state:STOPPED tries:0" {
		t.Error("Fail to encode the process starting event")
	}
}

func TestProcessRunningEvent(t *testing.T) {
	event := CreateProcessRunningEvent("proc-1", "group-1", "STARTING", 2766)
	if event.GetType() != "PROCESS_STATE_RUNNING" {
		t.Error("Fail to creating the process running event")
	}
	if event.GetBody() != "processname:proc-1 groupname:group-1 from_state:STARTING pid:2766" {
		t.Error("Fail to encode the process running event")
	}
}

func TestProcessBackoffEvent(t *testing.T) {
	event := CreateProcessBackoffEvent("proc-1", "group-1", "STARTING", 1)
	if event.GetType() != "PROCESS_STATE_BACKOFF" {
		t.Error("Fail to creating the process backoff event")
	}
	if event.GetBody() != "processname:proc-1 groupname:group-1 from_state:STARTING tries:1" {
		t.Error("Fail to encode the process backoff event")
	}
}

func TestProcessStoppingEvent(t *testing.T) {
	event := CreateProcessStoppingEvent("proc-1", "group-1", "STARTING", 2766)
	if event.GetType() != "PROCESS_STATE_STOPPING" {
		t.Error("Fail to creating the process stopping event")
	}
	if event.GetBody() != "processname:proc-1 groupname:group-1 from_state:STARTING pid:2766" {
		t.Error("Fail to encode the process stopping event")
	}
}

func TestProcessExitedEvent(t *testing.T) {
	event := CreateProcessExitedEvent("proc-1", "group-1", "RUNNING", 1, 2766)
	if event.GetType() != "PROCESS_STATE_EXITED" {
		t.Error("Fail to creating the process exited event")
	}
	if event.GetBody() != "processname:proc-1 groupname:group-1 from_state:RUNNING expected:1 pid:2766" {
		t.Error("Fail to encode the process exited event")
	}
}

func TestProcessStoppedEvent(t *testing.T) {
	event := CreateProcessStoppedEvent("proc-1", "group-1", "STOPPING", 2766)
	if event.GetType() != "PROCESS_STATE_STOPPED" {
		t.Error("Fail to creating the process stopped event")
	}
	if event.GetBody() != "processname:proc-1 groupname:group-1 from_state:STOPPING pid:2766" {
		t.Error("Fail to encode the process stopped event")
	}
}

func TestProcessFatalEvent(t *testing.T) {
	event := CreateProcessFatalEvent("proc-1", "group-1", "BACKOFF")
	if event.GetType() != "PROCESS_STATE_FATAL" {
		t.Error("Fail to creating the process fatal event")
	}
	if event.GetBody() != "processname:proc-1 groupname:group-1 from_state:BACKOFF" {
		t.Error("Fail to encode the process fatal event")
	}
}

func TestProcessUnknownEvent(t *testing.T) {
	event := CreateProcessUnknownEvent("proc-1", "group-1", "BACKOFF")
	if event.GetType() != "PROCESS_STATE_UNKNOWN" {
		t.Error("Fail to creating the process unknown event")
	}
	if event.GetBody() != "processname:proc-1 groupname:group-1 from_state:BACKOFF" {
		t.Error("Fail to encode the process unknown event")
	}
}
