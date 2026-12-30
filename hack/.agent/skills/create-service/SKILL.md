---
name: create-service
description: Instructions for creating a base service package following the standard sentinez pattern (e.g., iam service). Use this when tasked with creating a new gRPC service implementation.
---

# Creating a Standard Sentinez Service Package

**CRITICAL PREREQUISITE:** Before generating or implementing the service, you MUST read and apply the rules from the `go-style-guide` skill. All generated code must strictly follow the Uber Go Style Guide conventions.

**PROJECT CONVENTIONS (enforced by `.golangci.yaml`):** every Go file starts with the Apache 2.0 header (`// Copyright 2026 Duc-Hung Ho.`, copy it from any existing file); lines are at most 80 columns (tab = 4) and functions at most 35 lines (`funlen`; use `// nolint:funlen` only when unavoidable, as the iam package does). Verify with `cd staging/src/github.com/sentinez/controlplane && golangci-lint run`.

**DOMAIN DEFINITION:** The protobuf definitions for the domain live in the `api` module at `api/proto/sentinez/apps/<domain>/v1/` (`<domain>.proto` for the service and `model.proto` for models, e.g. `apps/iam/v1/iam.proto`). Review them to understand the service interface, endpoints, and models. Generated code (`*.<domain>pb.go`, `*_grpc.<domain>pb.go`, `*_sz.<domain>pb.go`, `*.<domain>pb.gw.go`, `*.<domain>pb.validate.go`) is produced by that directory's `generate.sh` / `cd api && buf generate`; never edit it by hand. Proto packages are imported as `github.com/sentinez/sentinez/api/proto/sentinez/apps/<domain>/v1` with alias `<domain>pb`. The gRPC service name comes from the proto (e.g. `IdentityAccessManagementService`), so use the real generated names rather than `<Domain>Service` literally.

When asked to create a new service for a given functional domain, you must follow the standard service pattern established in the `sentinez` project (such as in `github.com/sentinez/controlplane/apps/iam/v1/service/service.go`).

## 1. File Structure and Package

The service should be placed in an appropriate package under `github.com/sentinez/controlplane/<domain>/v1/service`.
Use standard imports, especially:
- Protobuf generated code from `github.com/sentinez/sentinez/api/proto/sentinez/apps/<domain>/v1` (aliased as `<domain>pb`)
- Configuration types from `github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1` (aliased as `settingpb`)
- Repository interfaces from `github.com/sentinez/controlplane/apps/<domain>/v1/repos` (aliased as `<domain>repos`), never the packages below it: a service imports no database implementation (`dbx/sqlb`, `dbx/platform/*`), only the helpers of `dbx`; `internal/arch` fails otherwise
- Standard error handling from `github.com/sentinez/common/szerror`
- Transactions from `github.com/sentinez/common/szstorage/dbx` (`dbx.Transactor`)
- Logging from `github.com/sentinez/common/szlog`

## 2. Interface Implementation Assertion

Ensure the service struct implements the gRPC server interface generated from Protobuf.

```go
package <domain>svc

import (
	<domain>pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/<domain>/v1"
	// other imports...
)

var _ <domain>pb.<Domain>ServiceServer = (*<Domain>Service)(nil)
```

## 3. Define the Struct and Constructor

The struct implements the interface and holds dependencies like `config`, `dbx.Transactor` (if transactional operations are needed), and repository interfaces.

```go
type <Domain>Service struct {
	config  *settingpb.Config
	tx      dbx.Transactor
	<model> <domain>repos.I<Model>
	// Other dependencies...
}

func New(config *settingpb.Config,
	tx dbx.Transactor,
	<model> <domain>repos.I<Model>,
) *<Domain>Service {

	return &<Domain>Service{
		config:  config,
		tx:      tx,
		<model>: <model>,
	}
}
```

## 4. Implement RPC Methods

Each gRPC method defined in the proto file must be implemented by the service struct. Use the `szerror` package for unified gRPC error handling.

### Basic Method Signature

```go
func (srv *<Domain>Service) <MethodName>(ctx context.Context, 
	req *<domain>pb.<MethodName>Request) (*<domain>pb.<MethodName>Response, error) {
	
	// Implementation...

	return &<domain>pb.<MethodName>Response{}, nil
}
```

### Utilizing Repositories and Error Handling
When interacting with repositories, correctly handle missing rows or data validation using `szerror`.

```go
func (srv *<Domain>Service) Get<Model>(ctx context.Context, 
	req *<domain>pb.Get<Model>Request) (*<domain>pb.Get<Model>Response, error) {
	
	model, err := srv.<model>.Get(ctx, req.GetId())
	if err != nil {
		if szerror.IsNotFound(err) {
			return nil, szerror.StatusNotFoundF("<Model> not found: id=%s", req.GetId())
		}
		return nil, err
	}

	return &<domain>pb.Get<Model>Response{<Model>: model}, nil
}
```

### Transaction Support
If multiple repository writes need to be atomic, group them with `tx.Do`: the calls given the context of its function join the transaction, committed when the function returns nil, else rolled back. Pass that `ctx`, not the outer one.

```go
func (srv *<Domain>Service) Create<Model>(ctx context.Context, 
	req *<domain>pb.Create<Model>Request) (*<domain>pb.Create<Model>Response, error) {
	
	var model *<domain>pb.<Model>

	err := srv.tx.Do(ctx, func(ctx context.Context) error {
		var err error
		model, err = srv.<model>.Create(ctx, req.Get<Model>())

		return err
	})
	if err != nil {
		return nil, err
	}

	return &<domain>pb.Create<Model>Response{Id: model.Id}, nil
}
```

## 5. Testing Pattern

Create a `service_test.go` file in the same package to contain unit tests using `testify` and mocked repositories; `mock.MatchedBy(dbxtest.InTx)` matches the context of a write that must join the transaction.

```go
package <domain>svc

import (
	"context"
	"testing"
	
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	// Mock repo imports...
)

func Test<MethodName>(t *testing.T) {
	ctx := context.Background()

	// 1. Initialize mocks
	mock<Model>Repo := <model>mock.NewMockI<Model>(t)
	mock<Model>Repo.On("Get", mock.Anything, "test-id").
		Return(&<domain>pb.<Model>{Id: "test-id"}, nil)

	// 2. Setup the transactor, which counts how the transactions end
	tx := &dbxtest.Recorder{}

	// 3. Init Service
	svc := New(nil, tx, mock<Model>Repo)

	// 4. Assert method
	req := &<domain>pb.<MethodName>Request{Id: "test-id"}
	resp, err := svc.<MethodName>(ctx, req)
	
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "test-id", resp.<Model>.Id)
}
```

## Rules to Remember:
1. **Follow Go Style Guide:** Always apply the coding conventions from the `go-style-guide` skill.
2. Ensure you initialize models/responses safely to avoid `nil` pointer panics.
3. Group atomic writes with `dbx.Transactor.Do`.
4. Pass the appropriate request fields through to underlying repos as defined.
