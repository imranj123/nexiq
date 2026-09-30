// Package devicewire is the NEXIQ device protocol, v1: the frames a screen
// and the cloud exchange over the /v1/connect WebSocket, the manifest a
// screen fetches, and the identity both sides derive from the screen's key.
//
// The JSON Schemas in schemas/ are the contract; the Go types here mirror
// them, and the tests hold the two together against the fixtures in
// fixtures/. The cloud and the daemon both import this module, so they
// cannot disagree about a field name.
package devicewire
