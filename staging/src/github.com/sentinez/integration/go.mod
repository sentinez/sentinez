module github.com/sentinez/integration

go 1.27.1

replace (
	github.com/sentinez/contrib/pkg => ../contrib/pkg
	github.com/sentinez/core => ../core
	github.com/sentinez/pkg => ../pkg
	github.com/sentinez/scripting => ../scripting
	github.com/sentinez/sentinez/api => ../../../../../api
)

require (
	github.com/quasilyte/go-ruleguard/dsl v0.3.23
	github.com/sentinez/core v0.0.0-00010101000000-000000000000
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/google/jsonschema-go v0.4.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mark3labs/mcp-go v1.6.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.2 // indirect
	github.com/spf13/cast v1.7.1 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/text v0.42.0 // indirect
)
