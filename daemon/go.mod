module github.com/nexiq/signage/daemon

go 1.26.0

toolchain go1.26.8

require (
	github.com/godbus/dbus/v5 v5.2.2
	github.com/gorilla/websocket v1.5.3
	github.com/nexiq/signage/protocol/devicewire v0.0.0
)

require (
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	golang.org/x/sys v0.27.0 // indirect
	golang.org/x/text v0.42.0 // indirect
)

replace github.com/nexiq/signage/protocol/devicewire => ../protocol/devicewire
