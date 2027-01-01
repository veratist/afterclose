module github.com/veratist/afterclose

go 1.26.0

require (
	github.com/veratist/statementkit/bindings/go v0.8.1
	modernc.org/sqlite v1.64.0
)

// The darwin cgo directive names the static archive by path: resolve the
// binding from the native checkout beside libstatementkit_c.a.
replace github.com/veratist/statementkit/bindings/go => ./native/statementkit/bindings/go

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.49.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)
