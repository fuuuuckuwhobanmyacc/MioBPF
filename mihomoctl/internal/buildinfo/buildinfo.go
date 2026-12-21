// Package buildinfo carries the mihomoctl CLI build identity. It is kept in
// its own leaf package so both cmd and diagnosex can report it without an
// import cycle (cmd already imports diagnosex).
package buildinfo

// Version is the mihomoctl CLI version. It is intentionally independent of
// the module version in module.prop, but build.sh injects the real module
// version at link time via -X mihomoctl/internal/buildinfo.Version. Direct
// `go build` without that flag keeps this fallback for local/dev builds.
var Version = "1.0.0"
