package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Metadata-only synthetic stress case matching audit TECH-03; no PDF bytes
// or actual accounts are needed to measure list serialization.
func BenchmarkBillingSnapshot(b *testing.B) {
	for _, sample := range []struct{ n, codes int }{{100, 1}, {1000, 1}, {5000, 1}, {6000, 1}, {2000, 16}} {
		n := sample.n
		b.Run(fmt.Sprintf("%d-%dQR", n, sample.codes), func(b *testing.B) {
			ctx := context.Background()
			s, e := Open(b.TempDir())
			if e != nil {
				b.Fatal(e)
			}
			defer s.Close()
			tx, e := s.db.BeginTx(ctx, nil)
			if e != nil {
				b.Fatal(e)
			}
			code := `{"format":"url","raw":"https://example.invalid/` + strings.Repeat("x", 2000) + `","page":1,"fields":{},"issues":[]}`
			raw := `{"status":"found","codes":[` + strings.TrimSuffix(strings.Repeat(code+",", sample.codes), ",") + `],"warnings":[]}`
			for i := 1; i <= n; i++ {
				if _, e = tx.Exec("INSERT INTO documents(sha256, original_name,size, imported_at,source,qr_json) VALUES(?, 'Synthetic.pdf', 1,'2026-03-01T00:00:00Z','manual',?)", fmt.Sprintf("%064x", i), raw); e != nil {
					b.Fatal(e)
				}
			}
			if e = tx.Commit(); e != nil {
				b.Fatal(e)
			}
			b.Run("full", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					docs, e := s.Documents(ctx)
					if e != nil {
						b.Fatal(e)
					}
					payload, e := json.Marshal(docs)
					if e != nil {
						b.Fatal(e)
					}
					b.ReportMetric(float64(len(payload)), "json-B")
				}
			})
			b.Run("compact", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					snap, e := s.BillingSnapshot(ctx)
					if e != nil {
						b.Fatal(e)
					}
					payload, e := json.Marshal(snap)
					if e != nil {
						b.Fatal(e)
					}
					b.ReportMetric(float64(len(payload)), "json-B")
				}
			})
		})
	}
}
