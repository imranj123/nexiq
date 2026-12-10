module github.com/nexiq/signage/daemon

go 1.26.0

toolchain go1.26.11

require (
	github.com/godbus/dbus/v5 v5.2.2
	github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4
	github.com/nexiq/signage/protocol/devicewire v0.0.0
	golang.org/x/sys v0.27.0
)

require (
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	golang.org/x/net v0.26.0 // indirect
	golang.org/x/text v0.42.0 // indirect
)

replace github.com/nexiq/signage/protocol/devicewire => ../protocol/devicewire
