package capability

import (
	"fmt"
	"testing"
)

func BenchmarkSearchProfile(b *testing.B) {
	for _, size := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			caps := make([]Capability, size)
			descriptions := []string{
				"Search official framework documentation and API reference. 查询开发文档",
				"List activities and pipeline configuration settings. 列出流水线配置",
				"Read project assets and account metadata. 获取项目资源",
			}
			for i := range caps {
				caps[i] = Capability{
					ID:          fmt.Sprintf("docs.lookupRecord%05d", i),
					Description: descriptions[i%len(descriptions)],
					InputSchema: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"filter": map[string]any{"type": "string", "description": "Filter records by project or owner."},
							"limit":  map[string]any{"type": "integer", "description": "Maximum records to return."},
						},
					},
				}
			}
			b.Run("build", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					_ = NewSearchIndex(caps, nil)
				}
			})
			index := NewSearchIndex(caps, nil)
			for _, query := range []struct {
				name string
				text string
				hit  bool
			}{
				{"lexical", "framework documentation", true},
				{"typo", "documentaton", true},
				{"miss", "zzyzzfrob", false},
				{"han", "开发文档", true},
			} {
				b.Run(query.name, func(b *testing.B) {
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						if found := len(index.Search(query.text)) > 0; found != query.hit {
							b.Fatalf("unexpected result for %q: %v", query.text, found)
						}
					}
				})
			}
		})
	}
}
