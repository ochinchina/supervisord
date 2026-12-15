package main

import (
	"crypto/sha1" //nolint:gosec
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gorilla/rpc"
	"github.com/ochinchina/gorilla-xmlrpc/xml"
	"github.com/ochinchina/supervisord/process"
	"github.com/ochinchina/supervisord/util"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	log "github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
)

// XMLRPC mange the XML RPC servers
// start XML RPC servers to accept the XML RPC request from client side
type XMLRPC struct {
	mu            sync.Mutex
	listeners     map[string]net.Listener
	procCollector prometheus.Collector
}

type httpBasicAuth struct {
	user     string
	password string
	handler  http.Handler
}

// create a new HttpBasicAuth object with username, password and the http request handler
func newHTTPBasicAuth(user string, password string, handler http.Handler) *httpBasicAuth {
	return &httpBasicAuth{user: user, password: password, handler: handler}
}

func (h *httpBasicAuth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.user == "" || h.password == "" {
		h.handler.ServeHTTP(w, r)
		return
	}
	username, password, ok := r.BasicAuth()
	if ok {
		// check both so a wrong username costs the same as a wrong password
		userOK := secureCompare(username, h.user)
		passwordOK := h.checkPassword(password)
		if userOK && passwordOK {
			h.handler.ServeHTTP(w, r)
			return
		}
	}
	w.Header().Set("WWW-Authenticate", "Basic realm=\"supervisor\"")
	w.WriteHeader(401)
}

// isBcryptHash reports whether password is a bcrypt hash such as the ones
// produced by "htpasswd -B"
func isBcryptHash(password string) bool {
	for _, prefix := range []string{"$2a$", "$2b$", "$2y$"} {
		if strings.HasPrefix(password, prefix) {
			return true
		}
	}
	return false
}

// checkPassword reports whether password matches the configured password,
// which is either a bcrypt hash, "{SHA}" followed by the hex SHA-1 digest,
// or plaintext
func (h *httpBasicAuth) checkPassword(password string) bool {
	if isBcryptHash(h.password) {
		return bcrypt.CompareHashAndPassword([]byte(h.password), []byte(password)) == nil
	}
	if strings.HasPrefix(h.password, "{SHA}") {
		sum := sha1.Sum([]byte(password)) //nolint:gosec
		return secureCompare(hex.EncodeToString(sum[:]), h.password[5:])
	}
	return secureCompare(password, h.password)
}

// secureCompare compares two strings in constant time
func secureCompare(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// NewXMLRPC create a new XML RPC object
func NewXMLRPC() *XMLRPC {
	return &XMLRPC{listeners: make(map[string]net.Listener)}
}

// Stop network listening
func (p *XMLRPC) Stop() {
	log.Info("stop listening")
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, listener := range p.listeners {
		listener.Close()
	}
	p.listeners = make(map[string]net.Listener)
}

// StartUnixHTTPServer start http server on unix domain socket with path listenAddr. If both user and password are not empty, the user
// must provide user and password for basic authentication when making an XML RPC request.
func (p *XMLRPC) StartUnixHTTPServer(user string, password string, listenAddr string, s *Supervisor, startedCb func()) {
	os.Remove(listenAddr)
	p.startHTTPServer(user, password, "unix", listenAddr, s, make(map[string]*NodeLoginInfo), startedCb)
}

// StartInetHTTPServer start http server on tcp with path listenAddr. If both user and password are not empty, the user
// must provide user and password for basic authentication when making an XML RPC request.
func (p *XMLRPC) StartInetHTTPServer(user string, password string, listenAddr string, s *Supervisor, remoteSupervisors map[string]*NodeLoginInfo, startedCb func()) {
	p.startHTTPServer(user, password, "tcp", listenAddr, s, remoteSupervisors, startedCb)
}

func (p *XMLRPC) isHTTPServerStartedOnProtocol(protocol string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.listeners[protocol]
	return ok
}

func readFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}

	return b, nil
}

func getProgramConfigPath(programName string, s *Supervisor) string {
	c := s.activeConfig.GetProgram(programName)
	if c == nil {
		return ""
	}

	res := c.GetString("conf_file", "")
	return res
}

func readLogHtml(writer http.ResponseWriter, request *http.Request) {

	var b []byte
	var err error

	if HTTP != nil {
		var file http.File
		file, err = HTTP.Open("log.html")
		if err == nil {
			defer file.Close()
			b, err = io.ReadAll(file)
		}
	} else {
		b, err = readFile("webgui/log.html")
	}

	if err != nil {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	writer.WriteHeader(http.StatusOK)
	writer.Write(b)
}

func (p *XMLRPC) startHTTPServer(user string, password string, protocol string, listenAddr string, s *Supervisor, remoteSupervisors map[string]*NodeLoginInfo, startedCb func()) {
	if p.isHTTPServerStartedOnProtocol(protocol) {
		startedCb()
		return
	}
	if user != "" && strings.HasPrefix(password, "{SHA}") {
		log.WithFields(log.Fields{"addr": listenAddr, "protocol": protocol}).Warn("{SHA} password is an unsalted SHA-1 digest and unsuitable for password storage, use a bcrypt hash (htpasswd -nB) instead")
	}
	// Unregister any previously registered collector before creating a new one
	// so that config reloads don't accumulate stale collectors.
	p.mu.Lock()
	if p.procCollector != nil {
		prometheus.Unregister(p.procCollector)
	}
	p.procCollector = process.NewProcCollector(s.procMgr)
	prometheus.Register(p.procCollector)
	p.mu.Unlock()
	mux := http.NewServeMux()
	mux.Handle("/RPC2", newHTTPBasicAuth(user, password, p.createRPCServer(s)))

	supervisorRestful := NewSupervisorRestful(s).AddRemoteSupervisors(remoteSupervisors)

	progRestHandler := supervisorRestful.CreateProgramHandler()
	mux.Handle("/program/", newHTTPBasicAuth(user, password, progRestHandler))

	supervisorRestHandler := supervisorRestful.CreateSupervisorHandler()
	mux.Handle("/supervisor/", newHTTPBasicAuth(user, password, supervisorRestHandler))

	// 有bug已弃用
	logtailHandler := NewLogtail(s).CreateHandler()
	mux.Handle("/logtail/", newHTTPBasicAuth(user, password, logtailHandler))

	webguiHandler := NewSupervisorWebgui(s).CreateHandler()
	mux.Handle("/", newHTTPBasicAuth(user, password, webguiHandler))

	// conf 文件
	confHandler := NewConfApi(s).CreateHandler()
	mux.Handle("/conf/", newHTTPBasicAuth(user, password, confHandler))
	mux.HandleFunc("/confFile", func(writer http.ResponseWriter, request *http.Request) {
		b, err := readFile("webgui/conf.html")
		if err != nil {
			writer.WriteHeader(http.StatusNotFound)
			return
		}

		writer.WriteHeader(http.StatusOK)
		writer.Write(b)
	})

	// 读log.html文件
	mux.HandleFunc("/log", readLogHtml)

	mux.Handle("/metrics", promhttp.Handler())

	// 注册日志路由,可以查看日志目录
	entryList := s.activeConfig.GetPrograms()
	for _, c := range entryList {
		realName := c.GetProgramName()
		if realName == "" {
			continue
		}

		filePath := c.GetString("stdout_logfile", "")
		if filePath == "" {
			continue
		}
		dir := filepath.Dir(filePath)
		prefix := "/log/" + realName + "/"
		mux.Handle(prefix, newHTTPBasicAuth(user, password,
			http.StripPrefix(prefix, http.FileServer(http.Dir(dir)))))
	}

	listener, err := p.createListener(protocol, listenAddr, s)
	if err == nil {
		log.WithFields(log.Fields{"addr": listenAddr, "protocol": protocol}).Info("success to listen on address")
		p.mu.Lock()
		p.listeners[protocol] = listener
		p.mu.Unlock()
		startedCb()
		http.Serve(listener, mux)
	} else {
		startedCb()
		log.WithFields(log.Fields{"addr": listenAddr, "protocol": protocol}).Fatal("fail to listen on address")

	}

}

func (p *XMLRPC) createListener(protocol, listenAddr string, s *Supervisor) (net.Listener, error) {
	if protocol == "tcp" {
		if inetHttpServerConfig, ok := s.activeConfig.GetInetHTTPServer(); ok {
			tlsEnabled := inetHttpServerConfig.GetBool("tls_enable", false)
			if tlsEnabled {
				minVersion := inetHttpServerConfig.GetString("tls_min_version", "TLSv1.2")
				clientAuth := inetHttpServerConfig.GetBool("tls_client_auth", true)
				certFile := inetHttpServerConfig.GetString("tls_certfile", "")
				keyFile := inetHttpServerConfig.GetString("tls_keyfile", "")
				caCertFile := inetHttpServerConfig.GetString("tls_cacertfile", "")
				serverCert, err := tls.LoadX509KeyPair(certFile, keyFile)
				if err == nil {
					tlsConfig := &tls.Config{
						Certificates: []tls.Certificate{serverCert},
						ClientAuth:   util.ToClientAuth(clientAuth),
						MinVersion:   util.ToTLSVersion(minVersion),
					}
					clientCAPool, err := util.LoadCACert(caCertFile)
					if err == nil {
						tlsConfig.ClientCAs = clientCAPool
					}
					ln, err := tls.Listen(protocol, listenAddr, tlsConfig)
					if err == nil {
						return ln, nil
					}
				}
			}

		}

	}
	return net.Listen(protocol, listenAddr)
}

func (p *XMLRPC) createRPCServer(s *Supervisor) *rpc.Server {
	RPC := rpc.NewServer()
	xmlrpcCodec := xml.NewCodec()
	RPC.RegisterCodec(xmlrpcCodec, "text/xml")
	RPC.RegisterService(s, "")

	xmlrpcCodec.RegisterAlias("supervisor.getVersion", "Supervisor.GetVersion")
	xmlrpcCodec.RegisterAlias("supervisor.getAPIVersion", "Supervisor.GetVersion")
	xmlrpcCodec.RegisterAlias("supervisor.getIdentification", "Supervisor.GetIdentification")
	xmlrpcCodec.RegisterAlias("supervisor.getState", "Supervisor.GetState")
	xmlrpcCodec.RegisterAlias("supervisor.getPID", "Supervisor.GetPID")
	xmlrpcCodec.RegisterAlias("supervisor.readLog", "Supervisor.ReadLog")
	xmlrpcCodec.RegisterAlias("supervisor.clearLog", "Supervisor.ClearLog")
	xmlrpcCodec.RegisterAlias("supervisor.shutdown", "Supervisor.Shutdown")
	xmlrpcCodec.RegisterAlias("supervisor.restart", "Supervisor.Restart")
	xmlrpcCodec.RegisterAlias("supervisor.getProcessInfo", "Supervisor.GetProcessInfo")
	xmlrpcCodec.RegisterAlias("supervisor.getSupervisorVersion", "Supervisor.GetVersion")
	xmlrpcCodec.RegisterAlias("supervisor.getAllProcessInfo", "Supervisor.GetAllProcessInfo")
	xmlrpcCodec.RegisterAlias("supervisor.startProcess", "Supervisor.StartProcess")
	xmlrpcCodec.RegisterAlias("supervisor.startAllProcesses", "Supervisor.StartAllProcesses")
	xmlrpcCodec.RegisterAlias("supervisor.startProcessGroup", "Supervisor.StartProcessGroup")
	xmlrpcCodec.RegisterAlias("supervisor.stopProcess", "Supervisor.StopProcess")
	xmlrpcCodec.RegisterAlias("supervisor.stopProcessGroup", "Supervisor.StopProcessGroup")
	xmlrpcCodec.RegisterAlias("supervisor.stopAllProcesses", "Supervisor.StopAllProcesses")
	xmlrpcCodec.RegisterAlias("supervisor.signalProcess", "Supervisor.SignalProcess")
	xmlrpcCodec.RegisterAlias("supervisor.signalProcessGroup", "Supervisor.SignalProcessGroup")
	xmlrpcCodec.RegisterAlias("supervisor.signalAllProcesses", "Supervisor.SignalAllProcesses")
	xmlrpcCodec.RegisterAlias("supervisor.sendProcessStdin", "Supervisor.SendProcessStdin")
	xmlrpcCodec.RegisterAlias("supervisor.sendRemoteCommEvent", "Supervisor.SendRemoteCommEvent")
	xmlrpcCodec.RegisterAlias("supervisor.reloadConfig", "Supervisor.ReloadConfig")
	xmlrpcCodec.RegisterAlias("supervisor.addProcessGroup", "Supervisor.AddProcessGroup")
	xmlrpcCodec.RegisterAlias("supervisor.removeProcessGroup", "Supervisor.RemoveProcessGroup")
	xmlrpcCodec.RegisterAlias("supervisor.readProcessStdoutLog", "Supervisor.ReadProcessStdoutLog")
	xmlrpcCodec.RegisterAlias("supervisor.readProcessStderrLog", "Supervisor.ReadProcessStderrLog")
	xmlrpcCodec.RegisterAlias("supervisor.tailProcessStdoutLog", "Supervisor.TailProcessStdoutLog")
	xmlrpcCodec.RegisterAlias("supervisor.tailProcessStderrLog", "Supervisor.TailProcessStderrLog")
	xmlrpcCodec.RegisterAlias("supervisor.clearProcessLogs", "Supervisor.ClearProcessLogs")
	xmlrpcCodec.RegisterAlias("supervisor.clearAllProcessLogs", "Supervisor.ClearAllProcessLogs")
	xmlrpcCodec.RegisterAlias("supervisor.uploadConfig", "Supervisor.UploadConfig")

	return RPC
}
