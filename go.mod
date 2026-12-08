module github.com/Mi7teR/httpfn

go 1.27.3

require (
	github.com/go-playground/form v3.1.4+incompatible
	github.com/stretchr/testify v1.12.1
)

require (
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	gopkg.in/go-playground/assert.v1 v1.2.1 // indirect
)

// v0.1.0 had a different API (handler functions); use v0.2.0 or later.
retract v0.1.0
