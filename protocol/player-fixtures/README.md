# Player API fixtures

Samples of what `nexiqd` sends the TV over `player-openapi.yaml`: states, a program, a command, and a
raw event stream (comments, multi-line data, CRLF lines). Each side that reads the API parses them in
its tests: the shell (`shell/tests/daemon_test.cpp`) today. New fields go in additively; readers ignore
fields they don't know (`state-full.json` carries one).
