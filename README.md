[![Go Report Card](https://goreportcard.com/badge/github.com/ochinchina/supervisord)](https://goreportcard.com/report/github.com/ochinchina/supervisord)

> **Official source:** This is the official Go implementation of supervisord. Use [github.com/ochinchina/supervisord](https://github.com/ochinchina/supervisord) and its [releases](https://github.com/ochinchina/supervisord/releases) as the source for this project. Third-party forks are unofficial, are not maintained or endorsed here, and may contain changes that have not been reviewed by this project.

# Why this project?

The python script supervisord is a powerful tool used by a lot of guys to manage the processes. I like  supervisord too.

But this tool requires that the big python environment be installed in target system. In some situation, for example in the docker environment, the python is too big for us.

This project re-implements supervisord in go-lang. Compiled supervisord is very suitable for environments where python is not installed.

# Building the supervisord

Before compiling the supervisord, make sure the go-lang 1.11+ is installed in your environment.

To compile supervisord for **linux**, run following commands:

1. go generate
2. GOOS=linux go build -tags release -a -ldflags "-linkmode external -extldflags -static" -o supervisord

To compile supervisord for **windows**, run following commands on one `Windows PC`:

1. go mod tidy
2. go build -tags release -o supervisord.exe

# Run the supervisord

After a supervisord binary has been generated, create a supervisord configuration file and start the supervisord like this:

```Shell
$ cat supervisor.conf
[program:test]
command = /your/program args
$ supervisord -c supervisor.conf
```

supervisord runs in the foreground unless `-d` is given. For compatibility with Python supervisord it also accepts `-n`/`--nodaemon` (run in the foreground; overrides `-d`) and `-e`/`--loglevel <level>` (overrides `loglevel` in the configuration file).

Please note that config-file location autodetected in this order:

1. $CWD/supervisord.conf
2. $CWD/etc/supervisord.conf
3. /etc/supervisord.conf
4. /etc/supervisor/supervisord.conf (since Supervisor 3.3.0)
5. ../etc/supervisord.conf (Relative to the executable)
6. ../supervisord.conf (Relative to the executable)


# Run as daemon with web-ui

Add the inet interface in your configuration:

```ini
[inet_http_server]
port=127.0.0.1:9001
```

then run

```shell
$ supervisord -c supervisor.conf -d
```

In order to manage the daemon, you can use `supervisord ctl` subcommand, available subcommands are: `status`, `start`, `stop`, `shutdown`, `reload`.

```shell
$ supervisord ctl add group-1 program-1
$ supervisord ctl remove group-1 program-1
$ supervisord ctl update
$ supervisord ctl update group-1
$ supervisord ctl update all
$ supervisord ctl clear program-1 program-2
$ supervisord ctl clear all
$ supervisord ctl reread
$ supervisord ctl status
$ supervisord ctl status program-1 program-2...
$ supervisord ctl status group:*
$ supervisord ctl stop program-1 program-2...
$ supervisord ctl stop group:*
$ supervisord ctl stop all
$ supervisord ctl start program-1 program-2...
$ supervisord ctl start group:*
$ supervisord ctl start all
$ supervisord ctl restart program-1 program-2...
$ supervisord ctl restart group:*
$ supervisord ctl restart all
$ supervisord ctl shutdown
$ supervisord ctl reload
$ supervisord ctl signal <signal_name> <process_name> <process_name> ...
$ supervisord ctl signal <signal_name> all
$ supervisord ctl pid
$ supervisord ctl pid <process_name>
$ supervisord ctl pid all
$ supervisord ctl fg <process_name>
$ supervisord ctl tail <process_name> [stdout|stderr]
$ supervisord ctl tail -f <process_name> [stdout|stderr]
// upload the local program configuration file to supervisord through XMLRPC
$ supervisord ctl upload <program-config-file> [--persist] [--start]
```

Please note that `supervisor ctl` subcommand works correctly only if http server is enabled in [inet_http_server], and **serverurl** correctly set. Unix domain socket is not currently supported for this pupose.

Serverurl parameter detected in the following order:

- check if option -s or --serverurl is present, use this url
- check if -c option is present, and the "serverurl" in "supervisorctl" section is present, use "serverurl" in section "supervisorctl"
- check if "serverurl" in section "supervisorctl" is defined in autodetected supervisord.conf-file location and if it is - use found value
- use http://localhost:9001


# Check the version

Command "version" will show the current supervisord binary version.

```shell
$ supervisord version
```

# Supported features

## Http server

Http server can work via both unix domain socket and TCP. Basic auth is optional and supported too.

The unix domain socket setting is in the "unix_http_server" section.
The TCP http server setting is in "inet_http_server" section.

If both "inet_http_server" and "unix_http_server" are not set up in the configuration file, no http server will be started.

Basic auth is enabled when both **username** and **password** are set. The **password** can be given as:

- a bcrypt hash (recommended), as produced by `htpasswd -nbB <user> <password> | cut -d: -f2`, for example `password=$2y$05$...`. Python supervisord does not support this format and would treat the value as a plaintext password.
- `{SHA}` followed by the hex SHA-1 digest of the password, for example `password={SHA}82ab876d1387bfafe46cc1c8a2ef074eae50cb1d` for "thepassword". This format is kept for compatibility with Python supervisord, but an unsalted SHA-1 digest is weak and a warning is logged at startup when it is used.
- plaintext

The **password** in the "supervisorctl" section is sent by the client and must always be plaintext.

## Supervisord daemon settings

Following parameters configured in "supervisord" section:

- **logfile**. Where to put log of supervisord itself.
- **logfile_maxbytes**. Rotate log-file after it exceeds this length.
- **logfile_backups**. Number of rotated log-files to preserve.
- **logfile_timestamp_suffix**. if it is true, the log file suffix will be in format 2006-01-02T15:04:05, otherwise the log file suffix will be in number from 1 to **logfile_backups**, default is false. Log files that are not regular files, such as /dev/fd/1, never get a suffix
- **loglevel**. Logging verbosity, can be trace, debug, info, warning, error, fatal and panic (according to documentation of module used for this feature). Defaults to info.
- **pidfile**. Full path to file containing process id of current supervisord instance.
- **minfds**. Reserve al least this amount of file descriptors on supervisord startup. (Rlimit nofiles).
- **minprocs**. Reserve at least this amount of processes resource on supervisord startup. (Rlimit noproc).
- **identifier**. Identifier of this supervisord instance. Required if there is more than one supervisord run on one machine in same namespace.
- **exit_if_all_programs_max_retries** if it is true the supervisord application will exit if the number of serial failure for all the managed programs reaches their own **startretries**

## Supervised program settings

Supervised program settings configured in [program:programName] section and include these options:

- **command**. Command to supervise. It can be given as full path to executable or can be calculated via PATH variable. Command line parameters also should be supplied in this string. 
- **process_name**. the process name
- **numprocs**. number of process
- **numprocs_start**. ??
- **autostart**. Should be supervised command run on supervisord start? Defaults to **true**.
- **startsecs**. The total number of seconds which the program needs to stay running after a startup to consider the start successful (moving the process from the STARTING state to the RUNNING state). Set to 0 to indicate that the program needn’t stay running for any particular amount of time.
- **startretries**. The number of serial failure attempts that supervisord will allow when attempting to start the program before giving up and putting the process into an FATAL state. See Process States for explanation of the FATAL state.
- **autorestart**. Automatically re-run supervised command if it dies.
- **exitcodes**. The list of “expected” exit codes for this program used with autorestart. If the autorestart parameter is set to unexpected, and the process exits in any other way than as a result of a supervisor stop request, supervisord will restart the process if it exits with an exit code that is not defined in this list.
- **stopsignal**. Signal to send to command to gracefully stop it. If more than one stopsignal is configured, when stoping the program, the supervisor will send the signals to the program one by one with interval "stopwaitsecs". If the program does not exit after all the signals sent to the program, supervisord will kill the program.
- **stopwaitsecs**. Amount of time to wait before sending SIGKILL to supervised command to make it stop ungracefully.
- **stdin**. Use the `string://`, `file://`, or `command://` methods to set the standard input value.
- **stdout_logfile**. Where STDOUT of supervised command should be redirected. (Particular values described lower in this file).
- **stdout_logfile_maxbytes**. Log size after exceed which log will be rotated.
- **stdout_logfile_backups**. Number of rotated log-files to preserve.
- **stdout_logfile_timestamp_suffix**. if it is true, the log file suffix will be in format 2006-01-02T15-04-05, otherwise the log file suffix will be in number from 1 to **stdout_logfile_backups**, default is false. Log files that are not regular files, such as /dev/fd/1, never get a suffix
- **redirect_stderr**. Should STDERR be redirected to STDOUT.
- **stderr_logfile**. Where STDERR of supervised command should be redirected. (Particular values described lower in this file).
- **stderr_logfile_maxbytes**. Log size after exceed which log will be rotated.
- **stderr_logfile_backups**. Number of rotated log-files to preserve.
- **stderr_logfile_timestamp_suffix**. if it is true, the log file suffix will be in format 2006-01-02T15-04-05, otherwise the log file suffix will be in number from 1 to **stderr_logfile_backups**, default is false. Log files that are not regular files, such as /dev/fd/1, never get a suffix
- **environment**. List of VARIABLE=value to be passed to supervised program. It has higher priority than `envFiles`.
- **envFiles**. List of .env files to be loaded and passed to supervised program. 
- **priority**. The relative priority of the program in the start and shutdown ordering
- **user**. Sudo to this USER or USER:GROUP right before exec supervised command.
- **directory**. Jump to this path and exec supervised command there.
- **stopasgroup**. Also stop this program when stopping group of programs where this program is listed.
- **killasgroup**. Also kill this program when stopping group of programs where this program is listed.
- **restartPause**. Wait (at least) this amount of seconds after stopping supervised program before starts it again.
- **restart_when_binary_changed**. Boolean value (false or true) to control if the supervised command should be restarted when its executable binary changes. Defaults to false.
- **restart_cmd_when_binary_changed**. The command to restart the program if the program binary itself is changed.
- **restart_signal_when_binary_changed**. The signal sent to the program for restarting if the program binary is changed.
- **restart_directory_monitor**. Path to be monitored for restarting purpose.
- **restart_file_pattern**. If a file changes under restart_directory_monitor and filename matches this pattern, the supervised command will be restarted.
- **restart_cmd_when_file_changed**. The command to restart the program if any monitored files under **restart_directory_monitor** with pattern **restart_file_pattern** are changed.
- **restart_signal_when_file_changed**. The signal will be sent to the proram, such as Nginx, for restarting if any monitored files under **restart_directory_monitor** with pattern **restart_file_pattern** are changed.
- **oneshot** if it is true, the program will be a oneshot program. If the oneshot program is executed successfully, it will not be executed again.

- **depends_on**. Define supervised command start dependency. If program A depends on program B, C, the program B, C will be started before program A.
    ```
    [program:A]
    command = ...
    depends_on = B,C
    ```
    if a program depends on a oneshot program, the program can be started after the oneshot program is successfully executed
- **pre_start_hook** the script to run before starting the application.
- **pre_start_hook_retries** the max start retries for the start hook, default is 3
- **start_after_pre_start_hook_success** only start the program after the pre_start_hook succeed
- **pre_stop_hook** the script to run before stopping the application.
- **liveness check** parameters:
    - **liveness_check_script** the script to be executed for liveness checking, it can be one of following format：
        - http url, for example: http://127.0.0.1:8080/liveness -H "Content-Type: application/json" -d "this is data" --key-file <your-key-file.pem> --cert-file <your-cert-file.pem> --ca-file <your-ca-file.pem>
        - tcp, for example: tcp://127.0.0.1：8080
        - script, for example: /your/liveness/script.sh
    - **liveness_check_initial_delay** how long to wait before performing the first liveness check, default is 60
    - **liveness_check_period** how often the liveness check will be executed in seconds, default is 60
    - **liveness_check_timeout** the script execute timeout in seconds, default is 30
    - **liveness_check_success_threshold** minimum consecutive successes for the liveness check to be considered successful after having failed, default is 1
    - **liveness_check_success_action** the script to be executed after the liveness check becomes success, default is nothing to do
    - **liveness_check_failure_threshold** After a liveness check fails failureThreshold times successively, the program will be considered as failed
    - **liveness_check_failure_action** action to be token if liveness check is failed, default is **restart** it can be one of:
        - **restart** the program will be restarted
        - **stop** the program will be stopped
        - **script** the script to be executed
    

```ini
[program:A]
depends_on = B, C

[program:B]
...
[program:C]
...
```


## inet_http_server section settings
- **tls_enable** true to enable the tls, default is false
- **tls_certfile** path to the PEM-encoded TLS certificate file used to enable HTTPS for the inet HTTP server.
- **tls_keyfile** path to the PEM-encoded private key file used to enable HTTPS for the inet HTTP server. Both `tls_certfile` and `tls_keyfile` must be set for TLS to be enabled.
- **tls_cacertfile** path to a PEM-encoded CA certificate file used to verify client certificates when client authentication is enabled.
- **tls_min_version** minimum TLS version accepted by the server: `TLSv1.0`, `TLSv1.1`, `TLSv1.2`, or `TLSv1.3`. Defaults to `TLSv1.2`.
- **tls_client_auth** whether to require and verify a client certificate. Defaults to `true`; set to `false` to disable client certificate authentication.

```ini
[inet_http_server]
port=127.0.0.1:9001
#tls_enable=true
#tls_certfile=/path/to/cert.pem
#tls_keyfile=/path/to/key.pem
#tls_cacertfile=/path/to/cacert.pem
#tls_min_version=TLSv.12
#tls_client_auth=true
```

## Set default parameters for all supervised programs

All common parameters that are identical for all supervised programs can be defined once in "program-default" section and omitted in all other program sections.

In example below the VAR1 and VAR2 environment variables apply to both test1 and test2 supervised programs:

```ini
[program-default]
environment=VAR1="value1",VAR2="value2"
envFiles=global.env,prod.env

[program:test1]
...

[program:test2]
...

```

## Group

Section "group" is supported and you can set "programs" item

## Events

Supervisord 3.x defined events are supported partially. Now it supports following events:

- all process state related events
- process communication event
- remote communication event
- tick related events
- process log related events

## Logs

Supervisord can redirect stdout and stderr ( fields stdout_logfile, stderr_logfile ) of supervised programs to:

- **/dev/null**. Ignore the log - send it to /dev/null.
- **/dev/stdout**. Write log to STDOUT.
- **/dev/stderr**. Write log to STDERR.
- **syslog**. Send the log to local syslog service.
- **syslog @[protocol:]host[:port]**. Send log events to remote syslog server. Protocol must be "tcp" or "udp", if missing, "udp" assumed. If port is missing, for "udp" protocol, it's defaults to 514 and for "tcp" protocol, it's value is 6514.
- **file name**. Write log to specified file.

Multiple log files can be configured for the stdout_logfile and stderr_logfile with ',' as delimiter. For example:

```ini
stdout_logfile = test.log, /dev/stdout
```

### syslog settings

if write the log to the syslog, following additional parameter can be set like:
```ini
syslog_facility=local0
syslog_tag=test
syslog_stdout_priority=info
syslog_stderr_priority=err
```
- **syslog_facility**, can be one of(case insensitive): KERNEL, USER, MAIL, DAEMON, AUTH, SYSLOG, LPR, NEWS, UUCP, CRON, AUTHPRIV, FTP, LOCAL0~LOCAL7
- **syslog_stdout_priority**, can be one of(case insensitive): EMERG, ALERT, CRIT, ERR, WARN, NOTICE, INFO, DEBUG
- **syslog_stderr_priority**, can be one of(case insensitive): EMERG, ALERT, CRIT, ERR, WARN, NOTICE, INFO, DEBUG


# Web GUI

Supervisord has builtin web GUI: you can start, stop & check the status of program from the GUI for one/multi supervisord instances. Following picture shows a GUI with two nodes:

![alt text](https://github.com/ochinchina/supervisord/blob/master/go_supervisord_gui.png)

Please note that in order to see|use Web GUI you should configure it in /etc/supervisord.conf both in [inet_http_server] (and|or [unix_http_server] if you prefer unix domain socket) and [supervisorctl]:

If you like to check status of another supervisord instances, you need to configure additional parameters in section **inet_http_server**:
- **nodename** the node name which the supervisord is running, if it is not configured, it will be the host name of the supervisord is in running
- **remote_x_node** the xth remote node name
- **remote_x_port** the xth remote port
- **remote_x_user** the xth remote username
- **remote_x_password** the xth remote password
- **remote_x_tls_cacertfile** the PEM-encoded CA certificate file used to verify the xth remote node's TLS certificate. Setting this parameter enables HTTPS for the remote node.
- **remote_x_tls_certfile** path to the PEM-encoded client certificate file presented to the xth remote node when it requires mutual TLS authentication.
- **remote_x_tls_keyfile** path to the PEM-encoded private key matching **remote_x_tls_certfile**.
- **remote_x_tls_servername** server name used for TLS hostname verification when connecting to the xth remote node. Set this when the remote node's certificate name differs from its address.

If a supervisor configuration is provided to **supervisord ctl** command, the **supervisord ctl** will read the configuration of the section **supervisorctl**. Following parameters are added in the **supervisorctl** section to support TLS:

- **tls_cacertfile** the PEM-encoded CA certificate file used to verify the supervisord TLS certificate. Setting this parameter if HTTPS is enabled in supervisord http
- **tls_certfile** path to the PEM-encoded client certificate file for supervisord when it requires mutual TLS authentication.
- **tls_keyfile** path to the PEM-encoded private key matching **certfile**.
- **tls_servername** server name used for TLS hostname verification when connecting to the supervisord. Set this when the supervisord's certificate name differs from its address.

```ini
[inet_http_server]
nodename=node-1
port=127.0.0.1:9001
username=test1
password=thepassword
remote_1_node=node-2
remote_1_port=10.0.0.2:9001
remote_1_user=test1
remote_1_passwrod=test1
#remote_1_tls_cacertfile=/path/to/remote-1-ca.pem
#remote_1_tls_certfile=/path/to/client-1-cert.pem
#remote_1_tls_keyfile=/path/to/client-1-key.pem
#remote_1_tls_servername=remote-1.example.com
remote_2_node=node-3
remote_2_port=10.0.0.3:9001
remote_2_user=test2
remote_2_passwrod=test2
#remote_2_tls_cacertfile=/path/to/remote-2-ca.pem
#remote_2_tls_certfile=/path/to/client-2-cert.pem
#remote_2_tls_keyfile=/path/to/client-2-key.pem
#remote_2_tls_servername=remote-2.example.com

[supervisorctl]
serverurl=http://127.0.0.1:9001
username=test
password=test
#tls_cacertfile=/path/to/cacertfile.pem
#tls_certfile = /path/to/certfile.pem
#tls_keyfile = /path/to/tls_keyfile.pem
#tls_servername =tls_servername
```

# Usage from a Docker container

supervisord is compiled inside a Docker image to be used directly inside another image. Images are published to both GHCR (`ghcr.io/ochinchina/supervisord:latest`) and Docker Hub (`ochinchina/supervisord:latest`).

```Dockerfile
FROM debian:latest
COPY --from=ghcr.io/ochinchina/supervisord:latest /usr/local/bin/supervisord /usr/local/bin/supervisord
CMD ["/usr/local/bin/supervisord"]
```

# Integrate with Linux systemctl

The supervisord can be integrated with the linux systemctl. The following supervisord.service is an example for the systemctl integration:

```service
[Unit]
Description=Go Supervisord Process Manager
After=network.target

[Service]
Type=simple
User=root
Group=root
ExecStart=/usr/local/bin/supervisord -c /etc/supervisord.conf
ExecStop=/usr/local/bin/supervisord shutdown
ExecReload=/usr/local/bin/supervisord reload
Restart=on-failure
RestartSec=5s

# Security and Limit Configurations
LimitNOFILE=65536
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

Put to supervisord binary to /usr/local/bin and the configuration file to /etc/supervisord.conf. And put the above supervisord.service to systemctl required directory, for example, the supervisord.service will be put to directory /usr/lib/systemd/system for the ubuntu linux family.

Then the supervisord can be managed by systemctl and we can start/stop/restart it like:

```shell
systemctl daemon-reload
systemctl start supervisord
systemctl restart supervisord
systemctl stop supervisord
```

# Integrate with Prometheus

The Prometheus node exporter supported supervisord metrics are now integrated into the supervisor. So there is no need to deploy an extra node_exporter to collect the supervisord metrics. To collect the metrics, the port parameter in section "inet_http_server" must be configured and the metrics server is started on the path /metrics of the supervisor http server.

For example, if the port parameter in "inet_http_server" is "127.0.0.1:9001" and then the metrics server should be accessed in url "http://127.0.0.1:9001/metrics" 


# Register service

Autostart supervisord after os started. Look up supported platforms at [kardianos/service](https://github.com/kardianos/service).

```Shell
# install
sudo supervisord service install -c full_path_to_conf_file
# uninstall
sudo supervisord service uninstall
# start
supervisord service start
# stop
supervisord service stop
```

