package xmlrpcclient

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/ochinchina/supervisord/types"
	"github.com/ochinchina/supervisord/util"

	"github.com/ochinchina/gorilla-xmlrpc/xml"
)

// XMLRPCClient the supervisor XML RPC client library
type XMLRPCClient struct {
	serverurl  string
	user       string
	password   string
	caCertFile string
	certFile   string
	keyFile    string
	serverName string
	timeout    time.Duration
	verbose    bool
}

func (r *XMLRPCClient) SetServerName(s string) {
	r.serverName = s
}

func (r *XMLRPCClient) SetKeyFile(s string) {
	r.keyFile = s
}

func (r *XMLRPCClient) SetCertFile(s string) {
	r.certFile = s
}

// VersionReply the version reply message from supervisor
type VersionReply struct {
	Value string
}

// StartStopReply the program start/stop reply message from supervisor
type StartStopReply struct {
	Value bool
}

// ShutdownReply the program shutdown reply message
type ShutdownReply StartStopReply

// AllProcessInfoReply all the processes information from supervisor
type AllProcessInfoReply struct {
	Value []types.ProcessInfo
}

var emptyReader io.ReadCloser

func init() {
	var buf bytes.Buffer
	emptyReader = io.NopCloser(bytes.NewReader(buf.Bytes()))
}

// NewXMLRPCClient creates XMLRPCClient object
func NewXMLRPCClient(serverurl string, verbose bool) *XMLRPCClient {
	return &XMLRPCClient{serverurl: serverurl, timeout: 0, verbose: verbose}
}

// SetUser sets username for basic http auth
func (r *XMLRPCClient) SetUser(user string) {
	r.user = user
}

// SetPassword sets password for basic http auth
func (r *XMLRPCClient) SetPassword(password string) {
	r.password = password
}

// SetTimeout sets http request timeout
func (r *XMLRPCClient) SetTimeout(timeout time.Duration) {
	r.timeout = timeout
}

// SetCACertFile sets the CA certificate file for TLS
func (r *XMLRPCClient) SetCACertFile(caCertFile string) {
	r.caCertFile = caCertFile
}

// URL returns RPC url
func (r *XMLRPCClient) URL() string {
	return fmt.Sprintf("%s/RPC2", r.serverurl)
}

func (r *XMLRPCClient) createHTTPRequest(method string, url string, data interface{}) (*http.Request, error) {
	buf, _ := xml.EncodeClientRequest(method, data)
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(buf))
	if err != nil {
		if r.verbose {
			fmt.Println("Fail to create request:", err)
		}
		return nil, err
	}

	if len(r.user) > 0 && len(r.password) > 0 {
		req.SetBasicAuth(r.user, r.password)
	}

	req.Header.Set("Content-Type", "text/xml")

	return req, nil
}

func (r *XMLRPCClient) processResponse(resp *http.Response, processBody func(io.ReadCloser, error)) {
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		if r.verbose {
			fmt.Println("Bad Response:", resp.Status)
		}
		processBody(emptyReader, fmt.Errorf("Bad response with status code %d", resp.StatusCode))
	} else {
		processBody(resp.Body, nil)
	}
}

func (r *XMLRPCClient) postInetHTTP(method string, url string, data interface{}, processBody func(io.ReadCloser, error)) {
	req, err := r.createHTTPRequest(method, url, data)
	if err != nil {
		processBody(emptyReader, err)
		return
	}

	if r.timeout > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
		defer cancel()
		req = req.WithContext(ctx)
	}

	resp, err := util.CreateHttpClient(r.caCertFile, r.keyFile, r.certFile, r.serverName).Do(req)
	if err != nil {
		processBody(emptyReader, fmt.Errorf("Fail to send http request to supervisord: %s", err))
		return
	}
	r.processResponse(resp, processBody)

}

func (r *XMLRPCClient) postUnixHTTP(method string, path string, data interface{}, processBody func(io.ReadCloser, error)) {
	var conn net.Conn
	var err error
	if r.timeout > 0 {
		conn, err = net.DialTimeout("unix", path, r.timeout)
	} else {
		conn, err = net.Dial("unix", path)
	}
	if err != nil {
		processBody(emptyReader, fmt.Errorf("Fail to connect unix socket path: %s. %s", r.serverurl, err))
		return
	}
	defer conn.Close()

	if r.timeout > 0 {
		if err := conn.SetDeadline(time.Now().Add(r.timeout)); err != nil {
			processBody(emptyReader, err)
			return
		}
	}
	req, err := r.createHTTPRequest(method, "/RPC2", data)

	if err != nil {
		processBody(emptyReader, fmt.Errorf("Fail to create http request. %s", err))
		return
	}
	err = req.Write(conn)
	if err != nil {
		processBody(emptyReader, fmt.Errorf("Fail to write to unix socket %s", r.serverurl))
		return
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		processBody(emptyReader, fmt.Errorf("Fail to read response %s", err))
		return
	}
	r.processResponse(resp, processBody)

}

func (r *XMLRPCClient) post(method string, data interface{}, processBody func(io.ReadCloser, error)) {
	myurl, err := url.Parse(r.serverurl)
	if err != nil {
		fmt.Printf("Malform url:%s\n", myurl)
		return
	}
	switch myurl.Scheme {
	case "http", "https":
		r.postInetHTTP(method, r.URL(), data, processBody)
	case "unix":
		r.postUnixHTTP(method, myurl.Path, data, processBody)
	default:
		fmt.Printf("Unsupported URL scheme:%s\n", myurl.Scheme)
	}

}

// GetVersion sends http request to acquire software version of supervisord
func (r *XMLRPCClient) GetVersion() (reply VersionReply, err error) {
	ins := struct{}{}
	r.post("supervisor.getVersion", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

// GetAllProcessInfo requests all info about supervised processes
func (r *XMLRPCClient) GetAllProcessInfo() (reply AllProcessInfoReply, err error) {
	ins := struct{}{}
	r.post("supervisor.getAllProcessInfo", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})

	return
}

// ChangeProcessState requests to change given process state
func (r *XMLRPCClient) ChangeProcessState(change string, processName string) (reply StartStopReply, err error) {
	if !(change == "start" || change == "stop") {
		err = fmt.Errorf("Incorrect required state")
		return
	}

	ins := struct{ Value string }{processName}
	r.post(fmt.Sprintf("supervisor.%sProcess", change), &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})

	return
}

// StartProcessGroup start all the programs belong to the group
func (r *XMLRPCClient) StartProcessGroup(group string, wait bool) (reply struct{ ProcessStatuses []types.ProcessStatus }, err error) {

	ins := struct {
		Value string
		Wait  bool
	}{group, wait}
	r.post("supervisor.startProcessGroup", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})

	return
}

// StopProcessGroup stop all the programs belong to the group
func (r *XMLRPCClient) StopProcessGroup(group string, wait bool) (reply struct{ ProcessStatuses []types.ProcessStatus }, err error) {

	ins := struct {
		Value string
		Wait  bool
	}{group, wait}
	r.post("supervisor.stopProcessGroup", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})

	return
}

// StartAllProcess start all the processes managed by supervisord
func (r *XMLRPCClient) StartAllProcess(wait bool) (reply struct{ ProcessStatuses []types.ProcessStatus }, err error) {
	ins := struct{ Wait bool }{wait}
	r.post("supervisor.startAllProcesses", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

// StopAllProcess stop all the processes managed by supervisord
func (r *XMLRPCClient) StopAllProcess(wait bool) (reply struct{ ProcessStatuses []types.ProcessStatus }, err error) {
	ins := struct{ Wait bool }{wait}
	r.post("supervisor.stopAllProcesses", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

// Shutdown requests to shut down supervisord
func (r *XMLRPCClient) Shutdown() (reply ShutdownReply, err error) {
	ins := struct{}{}
	r.post("supervisor.shutdown", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}

	})

	return
}

// ReloadConfig requests supervisord to reload its configuration
func (r *XMLRPCClient) ReloadConfig() (reply types.ReloadConfigResult, err error) {
	ins := struct{}{}

	xmlProcMgr := NewXMLProcessorManager()
	reply.AddedGroup = make([]string, 0)
	reply.ChangedGroup = make([]string, 0)
	reply.RemovedGroup = make([]string, 0)
	i := 0
	xmlProcMgr.AddSwitchTypeProcessor("methodResponse/params/param/value/array/data/value/array/data/value", func() {
		i++
	})
	xmlProcMgr.AddLeafProcessor("methodResponse/params/param/value/array/data/value/array/data/value/array", func(value string) {
		switch i {
		case 0:
			reply.AddedGroup = append(reply.AddedGroup, value)
		case 1:
			reply.ChangedGroup = append(reply.ChangedGroup, value)
		case 2:
			reply.RemovedGroup = append(reply.RemovedGroup, value)
		}
	})
	result := struct{ Value [][][]string }{}
	r.post("supervisor.reloadConfig", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			//xmlProcMgr.ProcessXML(body)
			err = xml.DecodeClientResponse(body, &result)
			if err == nil {
				if len(result.Value) > 0 && len(result.Value[0]) == 3 {
					reply.AddedGroup = result.Value[0][0]
					reply.ChangedGroup = result.Value[0][1]
					reply.RemovedGroup = result.Value[0][2]
				}
			}

		}
	})
	return
}

// SignalProcess requests to send signal to program
func (r *XMLRPCClient) SignalProcess(signal string, name string) (reply types.BooleanReply, err error) {
	ins := types.ProcessSignal{Name: name, Signal: signal}
	r.post("supervisor.signalProcess", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

// SignalAll requests to send signal to all the programs
func (r *XMLRPCClient) SignalAll(signal string) (reply struct{ ProcessStatuses []types.ProcessStatus }, err error) {
	ins := struct{ Signal string }{signal}
	r.post("supervisor.signalAllProcesses", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})

	return
}

func (r *XMLRPCClient) SignalProcessGroup(name, signal string) (reply struct{ ProcessStatuses []types.ProcessStatus }, err error) {
	ins := struct {
		Name   string
		Signal string
	}{Name: name, Signal: signal}
	r.post("supervisor.signalProcessGroup", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

// GetProcessInfo requests given supervised process information
func (r *XMLRPCClient) GetProcessInfo(process string) (reply types.ProcessInfo, err error) {
	ins := struct{ Name string }{process}
	result := struct{ Reply types.ProcessInfo }{}
	r.post("supervisor.getProcessInfo", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &result)
			if err == nil {
				reply = result.Reply
			} else if r.verbose {
				fmt.Printf("Fail to decode to types.ProcessInfo\n")
			}
		}
	})

	return
}

// StartProcess Start a process
func (r *XMLRPCClient) StartProcess(process string, wait bool) (reply types.BooleanReply, err error) {
	ins := struct {
		Name string
		Wait bool
	}{
		Name: process,
		Wait: wait,
	}
	r.post("supervisor.startProcess", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
			if err == nil {
				return
			}
			ee, ok := err.(xml.Fault)
			if !ok {
				return
			}
			if ee.Code == ALREADY_STARTED {
				err = nil
			}
		}
	})
	return
}

// StopProcess Stop a process named by name
func (r *XMLRPCClient) StopProcess(process string, wait bool) (reply types.BooleanReply, err error) {
	ins := struct {
		Name string
		Wait bool
	}{
		Name: process,
		Wait: wait,
	}
	r.post("supervisor.stopProcess", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
			if err == nil {
				return
			}
			ee, ok := err.(xml.Fault)
			if !ok {
				return
			}
			if ee.Code == NOT_RUNNING {
				err = nil
			}
		}
	})
	return
}

// StartAllProcesses Start all processes listed in the configuration file
func (r *XMLRPCClient) StartAllProcesses(wait bool) (reply AllProcessInfoReply, err error) {
	ins := struct{ Wait bool }{wait}
	r.post("supervisor.startAllProcesses", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

// StopAllProcesses Stop all processes in the process list
func (r *XMLRPCClient) StopAllProcesses(wait bool) (reply AllProcessInfoReply, err error) {
	ins := struct{ Wait bool }{wait}
	r.post("supervisor.stopAllProcesses", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) ReadProcessStdoutLog(process string, offset int, length int) (reply struct{ LogData string }, err error) {
	ins := struct {
		Name   string
		Offset int
		Length int
	}{
		Name:   process,
		Offset: offset,
		Length: length,
	}

	r.post("supervisor.readProcessStdoutLog", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {

			err = xml.DecodeClientResponse(body, &reply)
			if reply.LogData == "<string></string>" {
				reply.LogData = ""
			}
		}
	})
	return

}

func (r *XMLRPCClient) ReadProcessStderrLog(process string, offset int, length int) (reply struct{ LogData string }, err error) {
	ins := struct {
		Name   string
		Offset int
		Length int
	}{
		Name:   process,
		Offset: offset,
		Length: length,
	}

	r.post("supervisor.readProcessStderrLog", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {

			err = xml.DecodeClientResponse(body, &reply)
			if reply.LogData == "<string></string>" {
				reply.LogData = ""
			}
		}
	})
	return

}

func (r *XMLRPCClient) TailProcessLog(process string, offset int, length int, logType string) (reply types.ProcessTailLog, err error) {
	ins := struct {
		Name   string
		Offset int
		Length int
	}{
		Name:   process,
		Offset: offset,
		Length: length,
	}
	operation := "supervisor.tailProcessStdoutLog"
	if logType == "stderr" {
		operation = "supervisor.tailProcessStderrLog"
	}

	r.post(operation, &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {

			err = xml.DecodeClientResponse(body, &reply)
			if reply.LogData == "<string></string>" {
				reply.LogData = ""
			}
		}
	})
	return
}

func (r *XMLRPCClient) SendProcessStdin(process string, text string) (reply types.BooleanReply, err error) {
	ins := struct {
		Name  string
		Chars string
	}{
		Name:  process,
		Chars: text,
	}
	r.post("supervisor.sendProcessStdin", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) ClearProcessLogs(process string) (reply types.BooleanReply, err error) {
	ins := struct {
		Name string
	}{
		Name: process,
	}
	r.post("supervisor.clearProcessLogs", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) ClearAllProcessLogs() (reply struct{ ProcessStatuses []types.ProcessStatus }, err error) {
	ins := struct {
	}{}
	r.post("supervisor.clearAllProcessLogs", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) ReadAndClearLog(process string, offset int, length int, logType string) (reply types.ProcessTailLog, err error) {
	ins := struct {
		Name   string
		Offset int
		Length int
	}{
		Name:   process,
		Offset: offset,
		Length: length,
	}
	operation := "supervisor.readAndClearProcessStdoutLog"
	if logType == "stderr" {
		operation = "supervisor.readAndClearProcessStderrLog"
	}

	r.post(operation, &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) CreateForground(process string) (reply struct{ Id string }, err error) {
	ins := struct{ Name string }{Name: process}

	r.post("supervisor.createForground", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)

		}

	})
	return
}

func (r *XMLRPCClient) GetForgroundStdout(process, id string) (reply struct{ LogData string }, err error) {
	ins := struct{ Name, Id string }{Name: process, Id: id}

	r.post("supervisor.getForgroundStdout", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
			if reply.LogData == "<string></string>" {
				reply.LogData = ""
			}
		}
	})
	return
}

func (r *XMLRPCClient) Restart() (reply struct{ Success bool }, err error) {
	ins := struct{}{}
	r.post("supervisor.restart", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) AddProcessGroup(group string) (reply struct{ Success bool }, err error) {
	ins := struct {
		Name string
	}{
		Name: group,
	}
	r.post("supervisor.addProcessGroup", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) RemoveProcessGroup(group string) (reply struct{ Success bool }, err error) {
	ins := struct {
		Name string
	}{
		Name: group,
	}
	r.post("supervisor.removeProcessGroup", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) GetSupervisordPID() (reply struct{ Pid int }, err error) {
	ins := struct {
	}{}
	r.post("supervisor.getPID", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}

func (r *XMLRPCClient) UploadConfig(configData string, persist bool, start bool) (reply struct{ Success bool }, err error) {
	ins := struct {
		ConfigData string
		Persist    bool
		Start      bool
	}{
		ConfigData: configData,
		Persist:    persist,
		Start:      start,
	}
	r.post("supervisor.uploadConfig", &ins, func(body io.ReadCloser, procError error) {
		err = procError
		if err == nil {
			err = xml.DecodeClientResponse(body, &reply)
		}
	})
	return
}
