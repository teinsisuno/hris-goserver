// Package buildinfo menyimpan metadata build yang diisi saat kompilasi.
package buildinfo

// Version diisi saat build rilis:
//
//	go build -ldflags "-X hris/internal/buildinfo.Version=1.2.3" -o hris.exe ./cmd/hris
//
// Harus berformat major.minor.patch agar cocok dengan server update.
var Version = "0.0.0"
