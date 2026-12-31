package trust_test

import (
	"testing"

	"github.com/diurnel/strictly/governance/axioms/demeter/trust"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

func TestDetect(t *testing.T) {
	boundary := trust.Establish(1, true)

	tests := []struct {
		name          string
		target        *artifact.Artifact
		wantExposures int
	}{
		{
			name: "violation: cashier hands wallet to stranger (customer.GetWallet().Deduct())",
			target: &artifact.Artifact{
				Path: "checkout.go",
				Contents: artifact.Contents{Behaviors: []artifact.Behavior{
					{
						Name: "Checkout",
						Body: artifact.Body{Chains: []artifact.Chain{
							{
								Initiator: "customer",
								Steps:     []string{"GetWallet", "Deduct"},
								At:        artifact.Location{Path: "checkout.go", Line: 12, Column: 9},
							},
						}},
					},
				}},
			},
			wantExposures: 1,
		},
		{
			name: "compliant: cashier asks immediate friend (customer.Pay())",
			target: &artifact.Artifact{
				Path: "checkout.go",
				Contents: artifact.Contents{Behaviors: []artifact.Behavior{
					{
						Name: "Checkout",
						Body: artifact.Body{Chains: []artifact.Chain{
							{
								Initiator: "customer",
								Steps:     []string{"Pay"},
								At:        artifact.Location{Path: "checkout.go", Line: 10, Column: 9},
							},
						}},
					},
				}},
			},
			wantExposures: 0,
		},
		{
			name: "compliant: customer manages own direct field wallet (c.wallet.Deduct())",
			target: &artifact.Artifact{
				Path: "customer.go",
				Contents: artifact.Contents{
					Types: []artifact.TypeSpec{
						{Name: "Customer", Definition: artifact.Definition{Fields: []artifact.FieldSpec{{Name: "wallet"}}}},
					},
					Behaviors: []artifact.Behavior{
						{
							Name:      "Pay",
							Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Customer", Alias: "c"}},
							Body: artifact.Body{Chains: []artifact.Chain{
								{
									Initiator: "c",
									Steps:     []string{"wallet", "Deduct"},
									At:        artifact.Location{Path: "customer.go", Line: 18, Column: 9},
								},
							}},
						},
					},
				},
			},
			wantExposures: 0,
		},
		{
			name: "violation: customer reaches too deep inside own wallet (c.wallet.GetPocket().Deduct())",
			target: &artifact.Artifact{
				Path: "customer.go",
				Contents: artifact.Contents{
					Types: []artifact.TypeSpec{
						{Name: "Customer", Definition: artifact.Definition{Fields: []artifact.FieldSpec{{Name: "wallet"}}}},
					},
					Behaviors: []artifact.Behavior{
						{
							Name:      "Pay",
							Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Customer", Alias: "c"}},
							Body: artifact.Body{Chains: []artifact.Chain{
								{
									Initiator: "c",
									Steps:     []string{"wallet", "GetPocket", "Deduct"},
									At:        artifact.Location{Path: "customer.go", Line: 22, Column: 9},
								},
							}},
						},
					},
				},
			},
			wantExposures: 1,
		},
		{
			name: "compliant: structural fluent interface where methods return same receiver type",
			target: &artifact.Artifact{
				Path: "query.go",
				Contents: artifact.Contents{Behaviors: []artifact.Behavior{
					{
						Name: "Filter",
						Signature: artifact.Signature{
							Receiver: artifact.Receiver{Type: "QueryBuilder", Alias: "q"},
							Result:   artifact.Named("", "QueryBuilder"),
						},
					},
					{
						Name: "Sort",
						Signature: artifact.Signature{
							Receiver: artifact.Receiver{Type: "QueryBuilder", Alias: "q"},
							Result:   artifact.Named("", "QueryBuilder"),
						},
					},
					{
						Name: "Run",
						Body: artifact.Body{Chains: []artifact.Chain{
							{
								Initiator: "query",
								Steps:     []string{"Filter", "Sort", "Execute"},
								At:        artifact.Location{Path: "query.go", Line: 30, Column: 12},
							},
						}},
					},
				}},
			},
			wantExposures: 0,
		},
		{
			name: "violation: fake fluent method that actually returns a different type",
			target: &artifact.Artifact{
				Path: "query.go",
				Contents: artifact.Contents{Behaviors: []artifact.Behavior{
					{
						Name: "GetSession",
						Signature: artifact.Signature{
							Receiver: artifact.Receiver{Type: "QueryBuilder", Alias: "q"},
							Result:   artifact.Named("", "DBSession"), // Different type -> stranger!
						},
					},
					{
						Name: "Run",
						Body: artifact.Body{Chains: []artifact.Chain{
							{
								Initiator: "query",
								Steps:     []string{"GetSession", "Close"},
								At:        artifact.Location{Path: "query.go", Line: 35, Column: 12},
							},
						}},
					},
				}},
			},
			wantExposures: 1,
		},
		{
			name: "compliant: package qualifier call (http.DefaultClient.Do())",
			target: &artifact.Artifact{
				Path: "client.go",
				Contents: artifact.Contents{Behaviors: []artifact.Behavior{
					{
						Name: "Send",
						Body: artifact.Body{Chains: []artifact.Chain{
							{
								Initiator:     "http",
								IsPackageCall: true,
								Steps:         []string{"DefaultClient", "Do"},
								At:            artifact.Location{Path: "client.go", Line: 14, Column: 5},
							},
						}},
					},
				}},
			},
			wantExposures: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertExposures(t, boundary, tc.target, tc.wantExposures)
		})
	}
}

// assertExposures checks that the audit of target alone, within boundary, finds want exposures.
func assertExposures(t *testing.T, boundary trust.Boundary, target *artifact.Artifact, want int) {
	t.Helper()
	got := trust.Detect(boundary, artifact.Assemble([]*artifact.Artifact{target}), target)
	if len(got) != want {
		t.Fatalf("got %d exposures, want %d (got: %+v)", len(got), want, got)
	}
}

// In Go a type and its methods may be spread over the files of a package,
// so the owner type is often declared in a different Artifact from the method being judged.
func TestDetect_OwnerTypeDeclaredInAnotherArtifact(t *testing.T) {
	boundary := trust.Establish(1, true)
	const pkg = "example.com/shop/ledger"

	declared := []artifact.TypeSpec{{Name: "Ledger", Definition: artifact.Definition{Fields: []artifact.FieldSpec{{Name: "entries"}}}}}
	ledger := &artifact.Artifact{
		Path:     "ledger/ledger.go",
		Package:  pkg,
		Contents: artifact.Contents{Types: declared},
	}
	declaring := func(types []artifact.TypeSpec, steps ...string) *artifact.Artifact {
		return &artifact.Artifact{
			Path:    "ledger/post.go",
			Package: pkg,
			Contents: artifact.Contents{Types: types, Behaviors: []artifact.Behavior{{
				Name:      "Post",
				Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Ledger", Alias: "l"}},
				Body:      artifact.Body{Chains: []artifact.Chain{{Initiator: "l", Steps: steps, At: artifact.Location{Path: "ledger/post.go", Line: 4}}}},
			}}},
		}
	}
	method := func(steps ...string) *artifact.Artifact { return declaring(nil, steps...) }

	t.Run("compliant: owned field resolved through the project (l.entries.add())", func(t *testing.T) {
		post := method("entries", "add")
		project := artifact.Assemble([]*artifact.Artifact{ledger, post})
		if got := trust.Detect(boundary, project, post); len(got) != 0 {
			t.Fatalf("got %d exposures, want 0 (got: %+v)", len(got), got)
		}
	})

	t.Run("violation: reaching past the owned field is still rejected (l.entries.GetPocket().Deduct())", func(t *testing.T) {
		post := method("entries", "GetPocket", "Deduct")
		project := artifact.Assemble([]*artifact.Artifact{ledger, post})
		got := trust.Detect(boundary, project, post)
		if len(got) != 1 || got[0].Depth != 2 {
			t.Fatalf("got %+v, want 1 exposure 2 hops deep", got)
		}
	})

	t.Run("violation: a same-named type of another package does not lend its fields", func(t *testing.T) {
		post := method("entries", "add")
		foreign := &artifact.Artifact{Path: "other/ledger.go", Package: "example.com/shop/other", Contents: artifact.Contents{Types: declared}}
		project := artifact.Assemble([]*artifact.Artifact{foreign, post})
		if got := trust.Detect(boundary, project, post); len(got) != 1 {
			t.Fatalf("got %d exposures, want 1", len(got))
		}
	})

	t.Run("without a project, only the Artifact itself is consulted", func(t *testing.T) {
		own := declaring(declared, "entries", "add")
		if got := trust.Detect(boundary, nil, own); len(got) != 0 {
			t.Fatalf("got %d exposures, want 0", len(got))
		}
		if got := trust.Detect(boundary, nil, method("entries", "add")); len(got) != 1 {
			t.Fatalf("got %d exposures, want 1", len(got))
		}
	})
}

func TestDetect_FluentMethodsDeclaredOutsideTheArtifact(t *testing.T) {
	boundary := trust.Establish(1, true)
	fluent := func(path, pkg string) *artifact.Artifact {
		return &artifact.Artifact{
			Path:    path,
			Package: pkg,
			Contents: artifact.Contents{Behaviors: []artifact.Behavior{
				{Name: "Where", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Query"}, Result: artifact.Named("", "Query")}},
				{Name: "Limit", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Query"}, Result: artifact.Named("", "Query")}},
			}},
		}
	}
	caller := func(imports ...artifact.Import) *artifact.Artifact {
		return &artifact.Artifact{
			Path:    "app/report.go",
			Package: "example.com/shop/app",
			Contents: artifact.Contents{
				Imports: imports,
				Behaviors: []artifact.Behavior{{
					Name: "Report",
					Body: artifact.Body{Chains: []artifact.Chain{{Initiator: "q", Steps: []string{"Where", "Limit", "Run"}, At: artifact.Location{Line: 9}}}},
				}},
			},
		}
	}

	t.Run("compliant: the builder lives in another file of the package", func(t *testing.T) {
		report := caller()
		project := artifact.Assemble([]*artifact.Artifact{fluent("app/query.go", "example.com/shop/app"), report})
		if got := trust.Detect(boundary, project, report); len(got) != 0 {
			t.Fatalf("got %+v, want no exposure", got)
		}
	})

	t.Run("compliant: the builder lives in an imported package of the Project", func(t *testing.T) {
		report := caller(artifact.Import{Path: "example.com/shop/query"})
		project := artifact.Assemble([]*artifact.Artifact{fluent("query/query.go", "example.com/shop/query"), report})
		if got := trust.Detect(boundary, project, report); len(got) != 0 {
			t.Fatalf("got %+v, want no exposure", got)
		}
	})

	t.Run("violation: a builder of a package the Artifact does not import lends nothing", func(t *testing.T) {
		report := caller()
		project := artifact.Assemble([]*artifact.Artifact{fluent("query/query.go", "example.com/shop/query"), report})
		if got := trust.Detect(boundary, project, report); len(got) != 1 {
			t.Fatalf("got %+v, want 1 exposure", got)
		}
	})

	t.Run("violation: without a project the builder of another file is unknown", func(t *testing.T) {
		if got := trust.Detect(boundary, nil, caller()); len(got) != 1 {
			t.Fatalf("got %+v, want 1 exposure", got)
		}
	})
}
