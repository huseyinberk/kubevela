/*
Copyright 2026 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package query

import (
	"context"
	"testing"

	"cuelang.org/go/cue"
	"github.com/kubevela/pkg/cue/cuex"
	cuexruntime "github.com/kubevela/pkg/cue/cuex/runtime"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	oamprovidertypes "github.com/oam-dev/kubevela/pkg/workflow/providers/types"
)

// compileGetApplicationTree compiles query.#GetApplicationTree for app
// default/<name> against cli and returns the compiled value together with the
// Application keys the provider read.
func compileGetApplicationTree(t *testing.T, cli client.Client, name string) (cue.Value, []client.ObjectKey) {
	t.Helper()
	var reads []client.ObjectKey
	cli = interceptor.NewClient(cli.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*v1beta1.Application); ok {
				reads = append(reads, key)
			}
			return c.Get(ctx, key, obj, opts...)
		},
	})
	pkg, err := cuexruntime.NewInternalPackage("query", GetTemplate(), GetProviders())
	require.NoError(t, err)
	ctx := oamprovidertypes.WithRuntimeParams(context.Background(), oamprovidertypes.RuntimeParams{KubeClient: cli})
	src := `import "vela/query"

r: query.#GetApplicationTree & {$params: app: {name: "` + name + `", namespace: "default"}}
`
	v, err := cuex.NewCompilerWithInternalPackages(pkg).CompileString(ctx, src)
	require.NoError(t, err)
	return v, reads
}

func TestGetApplicationTreeReadsTheAppFromParams(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, clientgoscheme.AddToScheme(scheme))
	require.NoError(t, v1beta1.AddToScheme(scheme))
	app := &v1beta1.Application{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "default"}}
	cli := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()

	v, reads := compileGetApplicationTree(t, cli, "demo")

	require.Equal(t, []client.ObjectKey{{Namespace: "default", Name: "demo"}}, reads)
	require.NoError(t, v.Validate())
	list := v.LookupPath(cue.ParsePath("r.$returns.list"))
	require.True(t, list.Exists(), "$returns.list should be filled")
	n, err := list.Len().Int64()
	require.NoError(t, err)
	require.Zero(t, n, "an app with no resource trackers has no applied resources")
	require.False(t, v.LookupPath(cue.ParsePath("r.$returns.err")).Exists())
}

func TestGetApplicationTreeReturnsTheReadError(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, clientgoscheme.AddToScheme(scheme))
	require.NoError(t, v1beta1.AddToScheme(scheme))
	cli := fake.NewClientBuilder().WithScheme(scheme).Build()

	v, reads := compileGetApplicationTree(t, cli, "missing")

	require.Equal(t, []client.ObjectKey{{Namespace: "default", Name: "missing"}}, reads)
	require.NoError(t, v.Validate())
	msg, err := v.LookupPath(cue.ParsePath("r.$returns.err")).String()
	require.NoError(t, err)
	require.Contains(t, msg, `"missing" not found`)
}
