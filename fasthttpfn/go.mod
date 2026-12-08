module github.com/Mi7teR/httpfn/fasthttpfn

go 1.27.3

require (
	github.com/Mi7teR/httpfn v0.3.0
	github.com/fasthttp/router v1.5.4
	github.com/stretchr/testify v1.12.1
	github.com/valyala/fasthttp v1.81.0
)

require (
	github.com/go-playground/form v3.1.4+incompatible // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/molecule-man/go-brrr v1.3.1 // indirect
	github.com/savsgio/gotils v0.0.0-20240704082632-aef3928b8a38 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/tools v0.52.0 // indirect
)

replace github.com/Mi7teR/httpfn => ../

// v0.1.0 was built for a different httpfn API; use v0.2.0 or later.
retract v0.1.0
