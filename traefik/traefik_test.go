package traefik

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/layer5io/meshery-adapter-library/adapter"
	"github.com/layer5io/meshery-adapter-library/meshes"
	internalconfig "github.com/layer5io/meshery-traefik-mesh/internal/config"
	"github.com/layer5io/meshkit/logger"
	"github.com/layer5io/meshkit/utils/events"
)

// fakeConfig serves a fixed set of operations to ApplyOperation.
type fakeConfig struct {
	operations adapter.Operations
}

func (f fakeConfig) SetKey(string, string) {}

func (f fakeConfig) GetKey(string) string { return "" }

func (f fakeConfig) GetObject(_ string, result interface{}) error {
	if operations, ok := result.(*adapter.Operations); ok {
		*operations = f.operations
	}
	return nil
}

func (f fakeConfig) SetObject(string, interface{}) error { return nil }

// When GitHub was not reachable at startup the version list is empty, and
// when no release matched it holds only blank entries. Installing or
// removing Traefik Mesh must then stream an error instead of panicking or
// reporting success with an empty version.
func TestApplyOperationWithoutTraefikVersion(t *testing.T) {
	for _, tc := range []struct {
		name     string
		versions []adapter.Version
	}{
		{"empty version list", []adapter.Version{}},
		{"blank version entries", []adapter.Version{"", "", ""}},
	} {
		for _, del := range []bool{false, true} {
			name := tc.name + " install"
			if del {
				name = tc.name + " remove"
			}
			t.Run(name, func(t *testing.T) {
				log, err := logger.New("traefik-test", logger.Options{
					Format: logger.TerminalLogFormat,
					Output: io.Discard,
				})
				if err != nil {
					t.Fatal(err)
				}
				streamer := events.NewEventStreamer()
				eventCh := make(chan interface{}, 1)
				streamer.Subscribe(eventCh)

				mesh := &Mesh{
					Adapter: adapter.Adapter{
						Config: fakeConfig{operations: adapter.Operations{
							internalconfig.TraefikMeshOperation: {
								Description: "Traefik Mesh",
								Versions:    tc.versions,
							},
						}},
						Log:           log,
						EventStreamer: streamer,
					},
				}

				err = mesh.ApplyOperation(context.Background(), adapter.OperationRequest{
					OperationName:     internalconfig.TraefikMeshOperation,
					Namespace:         "traefik-mesh",
					IsDeleteOperation: del,
				})
				if err != nil {
					t.Fatal(err)
				}

				select {
				case event := <-eventCh:
					response, ok := event.(*meshes.EventsResponse)
					if !ok {
						t.Fatalf("got event of type %T, want *meshes.EventsResponse", event)
					}
					if response.ErrorCode != ErrFetchTraefikVersionsCode {
						t.Errorf("error code = %q, want %q (summary %q)", response.ErrorCode, ErrFetchTraefikVersionsCode, response.Summary)
					}
					if !strings.HasPrefix(response.Summary, "Error while") {
						t.Errorf("summary = %q, want an error summary", response.Summary)
					}
				case <-time.After(10 * time.Second):
					t.Fatal("timed out waiting for the error event")
				}
			})
		}
	}
}

func TestTraefikVersion(t *testing.T) {
	operations := adapter.Operations{
		internalconfig.TraefikMeshOperation: {
			Versions: []adapter.Version{"v1.2.3", "v1.2.2"},
		},
	}
	version, err := traefikVersion(operations)
	if err != nil {
		t.Fatal(err)
	}
	if version != "v1.2.3" {
		t.Errorf("version = %q, want %q", version, "v1.2.3")
	}

	if _, err := traefikVersion(adapter.Operations{}); err == nil {
		t.Error("expected an error when the operation is missing")
	}
}
