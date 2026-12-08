module github.com/Mi7teR/httpfn/echofn

go 1.27.3

require (
	github.com/Mi7teR/httpfn v0.2.0
	github.com/labstack/echo/v5 v5.4.7
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/go-playground/form v3.1.4+incompatible // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

replace github.com/Mi7teR/httpfn => ../

// v0.1.0 was built for a different httpfn API; use v0.2.0 or later.
retract v0.1.0
