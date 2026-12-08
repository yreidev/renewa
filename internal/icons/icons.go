package icons

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/microcosm-cc/bluemonday"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/netguard"
	"golang.org/x/net/html"
)

//go:embed catalog.json.gz
var embeddedCatalogGz []byte

const (
	maxIconBytes     = 512 * 1024
	maxHTMLScanBytes = 512 * 1024
	browserIconUA    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36"
)

var (
	safeFilenameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}\.(svg|png|jpg|jpeg|webp|ico|gif)$`)
	safeSegmentRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,80}$`)
	monochromeHex  = map[string]bool{"000000": true, "181717": true, "111111": true, "0F0F0F": true, "222222": true}
)

type catalogEntry struct {
	Slug       string   `json:"s"`
	Title      string   `json:"t"`
	Hex        string   `json:"h"`
	Path       string   `json:"p"`
	Monochrome bool     `json:"-"`
	Tokens     []string `json:"-"`
}

var customBuiltinEntries = []catalogEntry{
	{
		Slug: "openai", Title: "OpenAI", Hex: "10A37F",
		Tokens: []string{"openai", "chatgpt", "gpt", "gpt-4"},
		Path:   "M22.2819 9.8211a5.9847 5.9847 0 0 0-.5157-4.9108 6.0462 6.0462 0 0 0-6.5098-2.9A6.0651 6.0651 0 0 0 4.9807 4.1818a5.9847 5.9847 0 0 0-3.9977 2.9 6.0462 6.0462 0 0 0 .7427 7.0966 5.98 5.98 0 0 0 .511 4.9107 6.051 6.051 0 0 0 6.5146 2.9001A5.9847 5.9847 0 0 0 13.2599 24a6.0557 6.0557 0 0 0 5.7718-4.2058 5.9894 5.9894 0 0 0 3.9977-2.9001 6.0557 6.0557 0 0 0-.7475-7.0729zm-9.022 12.6081a4.4755 4.4755 0 0 1-2.8764-1.0408l.1419-.0804 4.7783-2.7582a.7948.7948 0 0 0 .3927-.6813v-6.7369l2.02 1.1686a.071.071 0 0 1 .038.052v5.5826a4.504 4.504 0 0 1-4.4945 4.4944zm-9.6607-4.1254a4.4708 4.4708 0 0 1-.5346-3.0137l.142.0852 4.783 2.7582a.7712.7712 0 0 0 .7806 0l5.8428-3.3685v2.3324a.0804.0804 0 0 1-.0332.0615L9.74 19.9502a4.4992 4.4992 0 0 1-6.1408-1.6464zM2.3408 7.8956a4.485 4.485 0 0 1 2.3655-1.9728V11.6a.7664.7664 0 0 0 .3879.6765l5.8144 3.3543-2.0201 1.1685a.0757.0757 0 0 1-.071 0l-4.8303-2.7865A4.504 4.504 0 0 1 2.3408 7.872zm16.5963 3.8558L13.1038 8.364 15.1192 7.2a.0757.0757 0 0 1 .071 0l4.8303 2.7913a4.4944 4.4944 0 0 1-.6765 8.1042v-5.6772a.79.79 0 0 0-.407-.667zm2.0107-3.0231l-.142-.0852-4.7735-2.7818a.7759.7759 0 0 0-.7854 0L9.409 9.2297V6.8974a.0662.0662 0 0 1 .0284-.0615l4.8303-2.7866a4.4992 4.4992 0 0 1 6.6802 4.66zM8.3065 12.863l-2.02-1.1638a.0804.0804 0 0 1-.038-.0567V6.0742a4.4992 4.4992 0 0 1 7.3757-3.4537l-.142.0805L8.704 5.459a.7948.7948 0 0 0-.3927.6813zm1.0976-2.3654l2.602-1.4998 2.6069 1.4998v2.9994l-2.5974 1.4997-2.6067-1.4997Z",
	},
	{
		Slug: "microsoft", Title: "Microsoft", Hex: "00A4EF",
		Tokens: []string{"microsoft", "office", "office365", "m365", "azure", "xbox", "onedrive"},
		Path:   "M1 1h10.4v10.4H1V1zm11.6 0H23v10.4H12.6V1zM1 12.6h10.4V23H1V12.6zm11.6 0H23V23H12.6V12.6z",
	},
	{
		Slug: "adobe", Title: "Adobe", Hex: "FF0000",
		Tokens: []string{"adobe", "photoshop", "creative cloud"},
		Path:   "M14.86 3H23v19zM9.14 3H1v19zM12 10l5.18 12h-3.44l-1.56-3.82H8.46z",
	},
	{
		Slug: "aws", Title: "AWS", Hex: "FF9900",
		Tokens: []string{"aws", "amazon", "lightsail", "ec2", "prime"},
		Path:   "M18.75 11.35a4.32 4.32 0 0 1-.79-.08 3.9 3.9 0 0 1-.73-.23l-.17-.08a.35.35 0 0 1-.16-.31v-.88a.29.29 0 0 1 .3-.29c.07 0 .14.02.21.06a3.5 3.5 0 0 0 1.25.25c.66 0 1.07-.26 1.07-.75 0-.34-.2-.57-.83-.77l-.7-.22c-1.02-.32-1.51-.95-1.51-1.85 0-1.18.92-1.97 2.27-1.97.45 0 .92.08 1.28.22.17.07.25.18.25.35v.82a.28.28 0 0 1-.29.29c-.07 0-.15-.03-.24-.07a2.84 2.84 0 0 0-1.01-.19c-.6 0-.96.24-.96.69 0 .35.22.56.9.77l.68.21c1 .32 1.48.92 1.48 1.83 0 1.25-.94 2.04-2.3 2.04zm-8.44-.11-.98-3.9-.98 3.9a.34.34 0 0 1-.34.27h-1.08a.32.32 0 0 1-.32-.25L4.82 4.7a.36.36 0 0 1-.02-.12.24.24 0 0 1 .26-.24h1.16a.33.33 0 0 1 .34.27l1.02 4.44 1.07-4.44a.34.34 0 0 1 .34-.27h.93a.34.34 0 0 1 .34.27l1.06 4.44 1.02-4.44a.33.33 0 0 1 .34-.27h1.11a.24.24 0 0 1 .26.24c0 .04 0 .08-.02.12l-1.78 6.56a.32.32 0 0 1-.32.25h-1.08a.34.34 0 0 1-.34-.27zM20.62 17.24c-2.55 1.88-6.25 2.88-9.43 2.88-4.47 0-8.49-1.65-11.53-4.4-.24-.22-.03-.52.26-.35 3.28 1.91 7.34 3.06 11.53 3.06 2.83 0 5.94-.59 8.8-1.8.43-.19.79.28.37.61zm1.07-1.22c-.33-.42-2.16-.2-2.99-.1-.25.03-.29-.19-.06-.35 1.46-1.03 3.86-.73 4.14-.39.28.35-.07 2.75-1.45 3.9-.21.18-.41.08-.32-.15.31-.78 1.01-2.49.68-2.91z",
	},
	{
		Slug: "bandwagonhost", Title: "BandwagonHOST", Hex: "4F46E5",
		Tokens: []string{"bandwagonhost", "bandwagon", "bwh", "搬瓦工"},
		Path:   "M3 5.5A2.5 2.5 0 0 1 5.5 3h13A2.5 2.5 0 0 1 21 5.5v3A2.5 2.5 0 0 1 18.5 11h-13A2.5 2.5 0 0 1 3 8.5v-3Zm3.5 1a1 1 0 1 0 0 2 1 1 0 0 0 0-2ZM10 7a.75.75 0 0 0 0 1.5h7.5a.75.75 0 0 0 0-1.5H10ZM3 15.5A2.5 2.5 0 0 1 5.5 13h13a2.5 2.5 0 0 1 2.5 2.5v3a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 18.5v-3Zm3.5 1a1 1 0 1 0 0 2 1 1 0 0 0 0-2ZM10 17a.75.75 0 0 0 0 1.5h4.5a.75.75 0 0 0 0-1.5H10Zm7.5-.25-1.75 2.25h1.5L16.5 21l2.75-2.5h-1.5l.75-1.75Z",
	},
	{
		Slug: "dmit", Title: "DMIT", Hex: "0284C7",
		Tokens: []string{"dmit"},
		Path:   "M12 2 22 12 12 22 2 12 12 2Zm0 4.24L6.24 12 12 17.76 17.76 12 12 6.24Zm0 2.76 3 3-3 3-3-3 3-3Z",
	},
	{
		Slug: "cloudcone", Title: "CloudCone", Hex: "F59E0B",
		Tokens: []string{"cloudcone"},
		Path:   "M7.5 17.5h9.25a4.25 4.25 0 0 0 .82-8.42A5.75 5.75 0 0 0 6.4 7.75 4.5 4.5 0 0 0 7.5 17.5Zm4.5 4.25-3.25-3.25h6.5L12 21.75Z",
	},
	{
		Slug: "racknerd", Title: "RackNerd", Hex: "2563EB",
		Tokens: []string{"racknerd"},
		Path:   "M4 4.5A1.5 1.5 0 0 1 5.5 3h13A1.5 1.5 0 0 1 20 4.5v3A1.5 1.5 0 0 1 18.5 9h-13A1.5 1.5 0 0 1 4 7.5v-3ZM4 10.5A1.5 1.5 0 0 1 5.5 9h13a1.5 1.5 0 0 1 1.5 1.5v3a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 13.5v-3ZM4 16.5A1.5 1.5 0 0 1 5.5 15h13a1.5 1.5 0 0 1 1.5 1.5v3a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 19.5v-3ZM7 5.25a.75.75 0 1 0 0 1.5.75.75 0 0 0 0-1.5Zm0 6a.75.75 0 1 0 0 1.5.75.75 0 0 0 0-1.5Zm0 6a.75.75 0 1 0 0 1.5.75.75 0 0 0 0-1.5Z",
	},
}

var aliasExpansions = map[string][]string{
	"油管": {"youtube", "youtubemusic"},
	"网飞": {"netflix"}, "奶飞": {"netflix"}, "奈飞": {"netflix"},
	"声破天": {"spotify"}, "苹果": {"apple", "icloud"}, "微软": {"microsoft"},
	"谷歌": {"google", "googlecloud"}, "搬瓦工": {"bandwagonhost"},
	"阿里云": {"alibabacloud"}, "腾讯云": {"tencent"},
	"b站": {"bilibili"}, "哔哩哔哩": {"bilibili"}, "大会员": {"bilibili"},
	"电报": {"telegram"}, "推特": {"x"}, "多邻国": {"duolingo"},
	"甲骨文": {"oracle"}, "亚马逊": {"aws"}, "密码": {"1password", "bitwarden"},
	"chatgpt": {"openai"}, "gpt": {"openai"}, "let's encrypt": {"letsencrypt"},
}

var (
	catalogOnce    sync.Once
	catalogList    []catalogEntry
	catalogBySlug  map[string]catalogEntry
	svgPolicyOnce  sync.Once
	svgCleanPolicy *bluemonday.Policy
)

func loadCatalog() ([]catalogEntry, map[string]catalogEntry) {
	catalogOnce.Do(func() {
		catalogBySlug = make(map[string]catalogEntry, 3600)
		for _, c := range customBuiltinEntries {
			c.Monochrome = monochromeHex[c.Hex]
			catalogBySlug[c.Slug] = c
		}
		zr, err := gzip.NewReader(bytes.NewReader(embeddedCatalogGz))
		if err == nil {
			defer zr.Close()
			var decoded []catalogEntry
			if json.NewDecoder(zr).Decode(&decoded) == nil {
				for _, e := range decoded {
					if _, exists := catalogBySlug[e.Slug]; exists {
						continue
					}
					if e.Slug == "jetbrains" {
						e.Hex = "FE315D"
					}
					e.Monochrome = e.Slug != "jetbrains" && monochromeHex[e.Hex]
					e.Tokens = []string{e.Slug, strings.ToLower(e.Title)}
					catalogBySlug[e.Slug] = e
				}
			}
		}
		catalogList = make([]catalogEntry, 0, len(catalogBySlug))
		for _, e := range catalogBySlug {
			catalogList = append(catalogList, e)
		}
	})
	return catalogList, catalogBySlug
}

func svgPolicy() *bluemonday.Policy {
	svgPolicyOnce.Do(func() {
		p := bluemonday.NewPolicy()
		p.AllowElements(
			"svg", "g", "path", "circle", "rect", "polygon", "polyline", "line", "ellipse",
			"defs", "linearGradient", "radialGradient", "stop", "clipPath", "mask", "title", "symbol", "use",
		)
		p.AllowAttrs(
			"xmlns", "viewBox", "width", "height", "fill", "stroke", "stroke-width", "stroke-linecap",
			"stroke-linejoin", "stroke-dasharray", "stroke-dashoffset", "opacity", "fill-opacity",
			"stroke-opacity", "fill-rule", "clip-rule", "d", "cx", "cy", "r", "rx", "ry", "x", "y",
			"x1", "y1", "x2", "y2", "points", "transform", "id", "offset", "stop-color", "stop-opacity",
			"gradientUnits", "gradientTransform", "clip-path", "mask", "role", "aria-label", "aria-hidden",
		).Globally()
		svgCleanPolicy = p
	})
	return svgCleanPolicy
}

// SanitizeSVG strips any scriptable elements, event attributes, and unsafe URLs using bluemonday allowlist policy.
func SanitizeSVG(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	start := strings.Index(strings.ToLower(trimmed), "<svg")
	end := strings.LastIndex(strings.ToLower(trimmed), "</svg>")
	if start < 0 || end < 0 || end <= start {
		return "", ledger.NewError(http.StatusBadRequest, "INVALID_SVG", "内容不是合法的 SVG 图像")
	}
	cleaned := strings.TrimSpace(svgPolicy().Sanitize(trimmed[start : end+6]))
	// bluemonday lowercases camelCase SVG attributes like viewBox -> restore standard SVG casing
	cleaned = strings.ReplaceAll(cleaned, "viewbox=", "viewBox=")
	cleaned = strings.ReplaceAll(cleaned, "lineargradient", "linearGradient")
	cleaned = strings.ReplaceAll(cleaned, "radialgradient", "radialGradient")
	cleaned = strings.ReplaceAll(cleaned, "gradientunits=", "gradientUnits=")
	cleaned = strings.ReplaceAll(cleaned, "gradienttransform=", "gradientTransform=")
	cleaned = strings.ReplaceAll(cleaned, "clippath", "clipPath")
	if !strings.Contains(cleaned, "<svg") || !strings.HasSuffix(cleaned, "</svg>") {
		return "", ledger.NewError(http.StatusBadRequest, "INVALID_SVG", "消毒后的 SVG 结构不完整")
	}
	return cleaned, nil
}

type Service struct {
	iconsDir   string
	demoMode   bool
	guard      *netguard.Guard
	memMu      sync.RWMutex
	memStorage map[string][]byte
}

func NewService(dataDir string, demoMode bool, guard *netguard.Guard) *Service {
	dir := ""
	if strings.TrimSpace(dataDir) != "" {
		dir = filepath.Join(dataDir, "uploads", "icons")
		_ = os.MkdirAll(dir, 0o750)
	}
	return &Service{
		iconsDir:   dir,
		demoMode:   demoMode,
		guard:      guard,
		memStorage: make(map[string][]byte),
	}
}

func (s *Service) writeLocal(filename string, data []byte) (string, error) {
	if !safeFilenameRe.MatchString(filename) {
		return "", ledger.NewError(http.StatusBadRequest, "INVALID_ICON_FILENAME", "无效的图标文件名")
	}
	if s.iconsDir != "" {
		if err := os.MkdirAll(s.iconsDir, 0o750); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(s.iconsDir, filename), data, 0o644); err != nil {
			return "", err
		}
	} else {
		s.memMu.Lock()
		s.memStorage[filename] = data
		s.memMu.Unlock()
	}
	return "/api/icons/uploads/" + filename, nil
}

func (s *Service) ReadUploaded(filename string) ([]byte, string, bool) {
	if !safeFilenameRe.MatchString(filename) {
		return nil, "", false
	}
	var data []byte
	if s.iconsDir != "" {
		b, err := os.ReadFile(filepath.Join(s.iconsDir, filename))
		if err != nil {
			return nil, "", false
		}
		data = b
	} else {
		s.memMu.RLock()
		b, ok := s.memStorage[filename]
		s.memMu.RUnlock()
		if !ok {
			return nil, "", false
		}
		data = b
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	return data, extToMime(ext), true
}

func (s *Service) GetBuiltinSVG(slug string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(slug))
	if !safeSegmentRe.MatchString(clean) {
		return "", false
	}
	_, bySlug := loadCatalog()
	entry, ok := bySlug[clean]
	if !ok {
		return "", false
	}
	fill := "#" + entry.Hex
	if entry.Monochrome {
		fill = "#18181B"
	}
	safeTitle := strings.NewReplacer("<", "", ">", "", "&", "", `"`, "").Replace(entry.Title)
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" role="img" aria-label="%s"><path fill="%s" d="%s"/></svg>`, safeTitle, fill, entry.Path)
	return svg, true
}

func (s *Service) Search(ctx context.Context, query string, limit int, includeOnline bool) []model.IconCandidate {
	if limit <= 0 || limit > 20 {
		limit = 8
	}
	builtin := s.searchBuiltin(query, minInt(limit, 6))
	out := append([]model.IconCandidate{}, builtin...)

	if includeOnline && len(out) < limit {
		online := s.searchIconify(ctx, query, limit-len(out)+2)
		seen := map[string]bool{}
		for _, item := range out {
			seen[item.ID] = true
		}
		for _, item := range online {
			if len(out) >= limit {
				break
			}
			if !seen[item.ID] {
				seen[item.ID] = true
				out = append(out, item)
			}
		}
	}
	return out
}

func (s *Service) Recommend(ctx context.Context, name, provider string, keywords []string, renewalURL string, limit int, includeOnline, includeFavicon bool) []model.IconCandidate {
	if limit <= 0 || limit > 12 {
		limit = 6
	}
	dedup := []model.IconCandidate{}
	seen := map[string]bool{}
	add := func(c model.IconCandidate) {
		if !seen[c.ID] && len(dedup) < limit {
			seen[c.ID] = true
			dedup = append(dedup, c)
		}
	}

	queries := append([]string{}, keywords...)
	if provider != "" {
		queries = append(queries, provider)
	}
	if name != "" {
		queries = append(queries, name)
	}
	for _, q := range queries {
		for _, hit := range s.searchBuiltin(q, 4) {
			add(hit)
		}
		if len(dedup) >= limit {
			break
		}
	}

	if includeOnline && len(dedup) < limit && len(queries) > 0 {
		for _, hit := range s.searchIconify(ctx, queries[0], limit-len(dedup)+2) {
			add(hit)
		}
	}
	if includeFavicon && renewalURL != "" && !s.demoMode && len(dedup) < limit {
		if fav, err := s.FetchFavicon(ctx, renewalURL); err == nil {
			add(fav)
		}
	}
	return dedup
}

func (s *Service) searchBuiltin(query string, limit int) []model.IconCandidate {
	tokens := expandTokens(query)
	if len(tokens) == 0 {
		return nil
	}
	entries, _ := loadCatalog()
	type scored struct {
		entry catalogEntry
		score int
	}
	hits := []scored{}
	for _, e := range entries {
		sc := scoreEntry(e, tokens)
		if sc > 0 {
			hits = append(hits, scored{entry: e, score: sc})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return len(hits[i].entry.Slug) < len(hits[j].entry.Slug)
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]model.IconCandidate, len(hits))
	for i, h := range hits {
		hexColor := "#" + h.entry.Hex
		out[i] = model.IconCandidate{
			ID:         "builtin:" + h.entry.Slug,
			Label:      h.entry.Title,
			Source:     "builtin",
			IconURL:    "/api/icons/svg/" + h.entry.Slug,
			BrandColor: &hexColor,
			Monochrome: h.entry.Monochrome,
		}
	}
	return out
}

func expandTokens(raw string) []string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return nil
	}
	set := map[string]bool{lower: true}
	for alias, exps := range aliasExpansions {
		if strings.Contains(lower, alias) {
			for _, ex := range exps {
				set[ex] = true
			}
		}
	}
	splitter := regexp.MustCompile(`[\s/·•,，._()（）\-]+`)
	for _, p := range splitter.Split(lower, -1) {
		if len(p) >= 2 {
			set[p] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}

func scoreEntry(e catalogEntry, tokens []string) int {
	best := 0
	titleLower := strings.ToLower(e.Title)
	for _, tok := range tokens {
		if len(tok) < 2 {
			continue
		}
		if e.Slug == tok || titleLower == tok {
			best = maxInt(best, 100)
			continue
		}
		for _, et := range e.Tokens {
			if et == tok {
				best = maxInt(best, 100)
			}
		}
		if strings.HasPrefix(e.Slug, tok) || strings.HasPrefix(titleLower, tok) {
			best = maxInt(best, 78)
		} else if len(e.Slug) >= 3 && strings.Contains(tok, e.Slug) {
			best = maxInt(best, 72)
		} else if len(tok) >= 5 && (strings.Contains(titleLower, tok) || strings.Contains(e.Slug, tok)) {
			best = maxInt(best, 42)
		}
	}
	return best
}

var iconifyPriority = map[string]int{
	"logos": 100, "skill-icons": 92, "simple-icons": 90, "devicon": 85,
	"vscode-icons": 78, "flat-color-icons": 72, "cib": 70, "fa6-brands": 68,
	"tabler": 45, "lucide": 42, "mdi": 40,
}

func iconifyMatchesQuery(iconName, query string) (bool, int) {
	q := strings.ToLower(strings.TrimSpace(query))
	qSlug := strings.ReplaceAll(q, " ", "-")
	cleanName := strings.TrimSuffix(strings.ToLower(iconName), "-icon")
	if cleanName == qSlug || iconName == qSlug {
		return true, 100
	}
	segments := strings.Split(cleanName, "-")
	for _, seg := range segments {
		if seg == qSlug {
			return true, 75
		}
	}
	if len(qSlug) >= 5 {
		for _, seg := range segments {
			if strings.HasPrefix(seg, qSlug) {
				return true, 45
			}
		}
	}
	return false, 0
}

func (s *Service) searchIconify(ctx context.Context, query string, limit int) []model.IconCandidate {
	tokens := expandTokens(query)
	ascii := ""
	for _, t := range tokens {
		if safeSegmentRe.MatchString(strings.ReplaceAll(t, " ", "-")) {
			ascii = t
			break
		}
	}
	if ascii == "" {
		ascii = strings.TrimSpace(query)
	}
	if len(ascii) < 2 {
		return nil
	}

	u := fmt.Sprintf("https://api.iconify.design/search?query=%s&limit=%d", url.QueryEscape(ascii), minInt(limit*4+10, 48))
	client := &http.Client{Timeout: 4500 * time.Millisecond}
	if s.guard != nil {
		client = s.guard.HTTPClient(4500 * time.Millisecond)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return nil
	}
	defer resp.Body.Close()

	var data struct {
		Icons []string `json:"icons"`
	}
	if json.NewDecoder(resp.Body).Decode(&data) != nil {
		return nil
	}

	type scoredIconify struct {
		id    string
		score int
	}
	valid := []scoredIconify{}
	for _, id := range data.Icons {
		parts := strings.Split(id, ":")
		if len(parts) != 2 || !safeSegmentRe.MatchString(parts[0]) || !safeSegmentRe.MatchString(parts[1]) {
			continue
		}
		ok, matchScore := iconifyMatchesQuery(parts[1], ascii)
		if !ok {
			continue
		}
		colScore := iconifyPriority[parts[0]]
		valid = append(valid, scoredIconify{
			id:    id,
			score: matchScore*2 + colScore,
		})
	}
	sort.SliceStable(valid, func(i, j int) bool {
		return valid[i].score > valid[j].score
	})
	if len(valid) > limit {
		valid = valid[:limit]
	}

	out := make([]model.IconCandidate, 0, len(valid))
	for _, item := range valid {
		parts := strings.Split(item.id, ":")
		prefix, name := parts[0], parts[1]
		label := strings.TrimSuffix(name, "-icon")
		out = append(out, model.IconCandidate{
			ID:         "iconify:" + item.id,
			Label:      fmt.Sprintf("%s (%s)", label, prefix),
			Source:     "iconify",
			IconURL:    fmt.Sprintf("/api/icons/iconify/%s/%s", prefix, name),
			Monochrome: prefix == "lucide" || prefix == "tabler" || prefix == "mdi",
		})
	}
	return out
}

func (s *Service) GetIconifySVG(ctx context.Context, prefix, name string) (string, error) {
	if !safeSegmentRe.MatchString(prefix) || !safeSegmentRe.MatchString(name) {
		return "", ledger.NewError(http.StatusBadRequest, "INVALID_ICON_ID", "无效的在线图标标识")
	}
	cacheFile := fmt.Sprintf("iconify-cache-%s-%s.svg", prefix, name)
	if data, _, ok := s.ReadUploaded(cacheFile); ok {
		return string(data), nil
	}
	target := fmt.Sprintf("https://api.iconify.design/%s/%s.svg?width=64&height=64", prefix, name)
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", ledger.NewError(http.StatusBadGateway, "ICONIFY_FETCH_FAILED", fmt.Sprintf("拉取在线图标失败（HTTP %d）", resp.StatusCode))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxIconBytes))
	if err != nil {
		return "", err
	}
	clean, err := SanitizeSVG(string(raw))
	if err != nil {
		return "", err
	}
	_, _ = s.writeLocal(cacheFile, []byte(clean))
	return clean, nil
}

// UploadCustom validates, sanitizes (if SVG), and persists a user-uploaded custom icon file locally.
func (s *Service) UploadCustom(label, rawBase64, mimeType string) (model.IconCandidate, error) {
	trimmed := strings.TrimSpace(rawBase64)
	if trimmed == "" {
		return model.IconCandidate{}, ledger.NewError(http.StatusBadRequest, "EMPTY_ICON_FILE", "图标文件内容为空")
	}
	if strings.HasPrefix(trimmed, "data:") {
		if comma := strings.Index(trimmed, ","); comma > 0 {
			header := trimmed[5:comma]
			if semi := strings.Index(header, ";"); semi > 0 && strings.TrimSpace(mimeType) == "" {
				mimeType = header[:semi]
			}
			trimmed = trimmed[comma+1:]
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(trimmed))
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimSpace(trimmed))
		if err != nil {
			return model.IconCandidate{}, ledger.NewError(http.StatusBadRequest, "INVALID_ICON_BASE64", "图标 Base64 解码失败")
		}
	}
	if len(decoded) == 0 {
		return model.IconCandidate{}, ledger.NewError(http.StatusBadRequest, "EMPTY_ICON_FILE", "图标文件内容为空")
	}
	if len(decoded) > maxIconBytes {
		return model.IconCandidate{}, ledger.NewError(http.StatusRequestEntityTooLarge, "ICON_TOO_LARGE", "自定义图标大小不能超过 512 KB")
	}

	cleanBuf, ext, vErr := validateAndNormalizeIconBytes(decoded, mimeType, label)
	if vErr != nil {
		return model.IconCandidate{}, vErr
	}
	sum := sha256.Sum256(cleanBuf)
	hash := hex.EncodeToString(sum[:])[:14]
	filename := fmt.Sprintf("custom-%s.%s", hash, ext)
	localURL, err := s.writeLocal(filename, cleanBuf)
	if err != nil {
		return model.IconCandidate{}, err
	}
	cleanLabel := strings.TrimSpace(label)
	if cleanLabel == "" {
		cleanLabel = "自定义图标"
	} else if len([]rune(cleanLabel)) > 36 {
		cleanLabel = string([]rune(cleanLabel)[:36])
	}
	return model.IconCandidate{
		ID:      "custom:" + hash,
		Label:   cleanLabel,
		Source:  "favicon",
		IconURL: localURL,
	}, nil
}

// FetchFavicon discovers and downloads a website's official favicon (or direct icon URL) with anti-WAF edge fallback.
func (s *Service) FetchFavicon(ctx context.Context, rawURL string) (model.IconCandidate, error) {
	if s.demoMode {
		return model.IconCandidate{}, ledger.NewError(http.StatusForbidden, "DEMO_MODE_RESTRICTED", "演示模式下已禁止抓取外部网站 Favicon，请使用品牌库或上传本地图标")
	}
	target := strings.TrimSpace(rawURL)
	if target == "" {
		return model.IconCandidate{}, ledger.NewError(http.StatusBadRequest, "INVALID_URL", "请输入有效的网站或图标地址")
	}
	if strings.HasPrefix(strings.ToLower(target), "data:image/") {
		return s.UploadCustom("内联图标", target, "")
	}
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		target = "https://" + target
	}
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" {
		return model.IconCandidate{}, ledger.NewError(http.StatusBadRequest, "INVALID_URL", "无效的网站 URL")
	}
	if err := s.guard.ValidateTarget(ctx, target); err != nil {
		return model.IconCandidate{}, ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
	}

	host := strings.ToLower(u.Hostname())
	safeHost := regexp.MustCompile(`[^a-z0-9-]`).ReplaceAllString(host, "-")
	if len(safeHost) > 32 {
		safeHost = safeHost[:32]
	}

	saveCandidate := func(rawBuf []byte, contentType, hintURL string) (model.IconCandidate, bool) {
		cleanBuf, ext, vErr := validateAndNormalizeIconBytes(rawBuf, contentType, hintURL)
		if vErr != nil || len(cleanBuf) == 0 {
			return model.IconCandidate{}, false
		}
		sum := sha256.Sum256(cleanBuf)
		hash := hex.EncodeToString(sum[:])[:12]
		filename := fmt.Sprintf("favicon-%s-%s.%s", safeHost, hash, ext)
		localURL, wErr := s.writeLocal(filename, cleanBuf)
		if wErr != nil {
			return model.IconCandidate{}, false
		}
		return model.IconCandidate{
			ID:      fmt.Sprintf("favicon:%s:%s", safeHost, hash),
			Label:   host + " 官网图标",
			Source:  "favicon",
			IconURL: localURL,
		}, true
	}

	client := s.guard.HTTPClient(5 * time.Second)
	candidates := []string{}
	directBlocked := false

	// 1. Inspect target URL directly (supports both direct image/SVG links and HTML pages)
	if req, rErr := http.NewRequestWithContext(ctx, http.MethodGet, target, nil); rErr == nil {
		req.Header.Set("User-Agent", browserIconUA)
		req.Header.Set("Accept", "text/html,image/svg+xml,image/webp,image/apng,image/*,*/*;q=0.8")
		if resp, dErr := client.Do(req); dErr == nil {
			ct := resp.Header.Get("Content-Type")
			finalURL := target
			if resp.Request != nil && resp.Request.URL != nil {
				finalURL = resp.Request.URL.String()
			}
			if resp.StatusCode == http.StatusOK {
				body, _ := io.ReadAll(io.LimitReader(resp.Body, maxHTMLScanBytes))
				_ = resp.Body.Close()
				// Check if user pasted a direct icon/image URL!
				if !looksLikeHTML(body, ct) {
					if item, ok := saveCandidate(body, ct, finalURL); ok {
						return item, nil
					}
				}
				inlineDataURIs, htmlLinks := parseHTMLIconLinks(body, finalURL)
				for _, dataURI := range inlineDataURIs {
					if item, uErr := s.UploadCustom(host+" 官网图标", dataURI, ""); uErr == nil {
						return item, nil
					}
				}
				candidates = append(candidates, htmlLinks...)
			} else {
				if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusTooManyRequests {
					directBlocked = true
				}
				_ = resp.Body.Close()
			}
		}
	}

	// 2. Standard origin paths (skipped if origin already returned 403/503 WAF challenge)
	if !directBlocked {
		origin := fmt.Sprintf("%s://%s", u.Scheme, u.Host)
		candidates = append(candidates,
			origin+"/favicon.svg",
			origin+"/apple-touch-icon.png",
			origin+"/favicon.ico",
		)
	}

	// 3. Global Favicon Edge Fallbacks (resolves sites behind Cloudflare Bot Fight / Turnstile 403 like dmit.io)
	bareHost := strings.TrimPrefix(host, "www.")
	candidates = append(candidates,
		fmt.Sprintf("https://t2.gstatic.com/faviconV2?client=SOCIAL&type=FAVICON&fallback_opts=TYPE,SIZE,URL&url=%s&size=128", url.QueryEscape(fmt.Sprintf("https://%s", host))),
	)
	if bareHost != host && bareHost != "" {
		candidates = append(candidates,
			fmt.Sprintf("https://t2.gstatic.com/faviconV2?client=SOCIAL&type=FAVICON&fallback_opts=TYPE,SIZE,URL&url=%s&size=128", url.QueryEscape(fmt.Sprintf("https://%s", bareHost))),
		)
	}
	candidates = append(candidates,
		fmt.Sprintf("https://icons.duckduckgo.com/ip3/%s.ico", url.PathEscape(host)),
	)
	if bareHost != host && bareHost != "" {
		candidates = append(candidates,
			fmt.Sprintf("https://icons.duckduckgo.com/ip3/%s.ico", url.PathEscape(bareHost)),
		)
	}

	seenURL := map[string]bool{}
	for _, iconURL := range candidates {
		if seenURL[iconURL] {
			continue
		}
		seenURL[iconURL] = true
		if s.guard.ValidateTarget(ctx, iconURL) != nil {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, iconURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", browserIconUA)
		req.Header.Set("Accept", "image/svg+xml,image/webp,image/apng,image/*,*/*;q=0.8")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			continue
		}
		ct := resp.Header.Get("Content-Type")
		buf, rErr := io.ReadAll(io.LimitReader(resp.Body, maxIconBytes))
		_ = resp.Body.Close()
		if rErr != nil || len(buf) == 0 || looksLikeHTML(buf, ct) {
			continue
		}
		if item, ok := saveCandidate(buf, ct, iconURL); ok {
			return item, nil
		}
	}

	return model.IconCandidate{}, ledger.NewError(
		http.StatusNotFound,
		"FAVICON_NOT_FOUND",
		"未能从该网站或图标边缘节点获取到可用图标，可直接粘贴图标图片直链或点击「上传本地图」",
	)
}

// Localize persists any selected builtin, Iconify, or external icon URL into DATA_DIR/uploads/icons/.
func (s *Service) Localize(ctx context.Context, iconURL string) (string, string, error) {
	trimmed := strings.TrimSpace(iconURL)
	if trimmed == "" {
		return "", "", nil
	}
	if strings.HasPrefix(trimmed, "/api/icons/uploads/") {
		fn := strings.TrimPrefix(trimmed, "/api/icons/uploads/")
		if !safeFilenameRe.MatchString(fn) {
			return "", "", ledger.NewError(http.StatusBadRequest, "INVALID_ICON_FILENAME", "无效的本地图标文件名")
		}
		return trimmed, fn, nil
	}
	if strings.HasPrefix(trimmed, "/api/icons/svg/") {
		slug := strings.ToLower(strings.TrimPrefix(trimmed, "/api/icons/svg/"))
		svg, ok := s.GetBuiltinSVG(slug)
		if !ok {
			return "", "", ledger.NewError(http.StatusNotFound, "ICON_NOT_FOUND", "未找到内置品牌图标")
		}
		fn := "brand-" + slug + ".svg"
		localURL, err := s.writeLocal(fn, []byte(svg))
		return localURL, fn, err
	}
	if strings.HasPrefix(trimmed, "/api/icons/iconify/") {
		rest := strings.TrimPrefix(trimmed, "/api/icons/iconify/")
		parts := strings.Split(rest, "/")
		if len(parts) != 2 {
			return "", "", ledger.NewError(http.StatusBadRequest, "INVALID_ICON_URL", "无效的在线图标路径")
		}
		svg, err := s.GetIconifySVG(ctx, parts[0], parts[1])
		if err != nil {
			return "", "", err
		}
		sum := sha256.Sum256([]byte(svg))
		hash := hex.EncodeToString(sum[:])[:8]
		fn := fmt.Sprintf("iconify-%s-%s-%s.svg", parts[0], parts[1], hash)
		localURL, err := s.writeLocal(fn, []byte(svg))
		return localURL, fn, err
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		if s.demoMode {
			return "", "", ledger.NewError(http.StatusForbidden, "DEMO_MODE_RESTRICTED", "演示模式下不支持拉取任意外部图标链接")
		}
		if err := s.guard.ValidateTarget(ctx, trimmed); err != nil {
			return "", "", ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
		}
		client := s.guard.HTTPClient(6 * time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed, nil)
		if err != nil {
			return "", "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", "", ledger.NewError(http.StatusBadGateway, "ICON_DOWNLOAD_FAILED", fmt.Sprintf("下载图标失败（HTTP %d）", resp.StatusCode))
		}
		ext := detectIconExt(resp.Header.Get("Content-Type"), trimmed)
		if ext == "" {
			return "", "", ledger.NewError(http.StatusBadRequest, "UNSUPPORTED_ICON_TYPE", "目标不是受支持的图片或 SVG 格式")
		}
		buf, err := io.ReadAll(io.LimitReader(resp.Body, maxIconBytes))
		if err != nil {
			return "", "", err
		}
		if ext == "svg" {
			clean, sErr := SanitizeSVG(string(buf))
			if sErr != nil {
				return "", "", sErr
			}
			buf = []byte(clean)
		}
		sum := sha256.Sum256(buf)
		fn := fmt.Sprintf("remote-%s.%s", hex.EncodeToString(sum[:])[:16], ext)
		localURL, err := s.writeLocal(fn, buf)
		return localURL, fn, err
	}
	return trimmed, "", nil
}

func parseHTMLIconLinks(rawHTML []byte, baseURL string) ([]string, []string) {
	doc, err := html.Parse(bytes.NewReader(rawHTML))
	if err != nil {
		return nil, nil
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, nil
	}
	type item struct {
		u    string
		prio int
	}
	var inlineDataURIs []string
	found := []item{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && strings.EqualFold(n.Data, "link") {
			var rel, href string
			for _, a := range n.Attr {
				switch strings.ToLower(a.Key) {
				case "rel":
					rel = strings.ToLower(a.Val)
				case "href":
					href = strings.TrimSpace(a.Val)
				}
			}
			if href != "" && (strings.Contains(rel, "icon") || strings.Contains(rel, "shortcut")) {
				if strings.HasPrefix(strings.ToLower(href), "data:image/") {
					inlineDataURIs = append(inlineDataURIs, href)
				} else if ref, pErr := url.Parse(href); pErr == nil {
					abs := base.ResolveReference(ref).String()
					prio := 50
					if strings.Contains(strings.ToLower(abs), ".svg") {
						prio = 100
					} else if strings.Contains(rel, "apple-touch-icon") {
						prio = 90
					} else if strings.Contains(strings.ToLower(abs), ".png") {
						prio = 80
					}
					found = append(found, item{u: abs, prio: prio})
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	sort.Slice(found, func(i, j int) bool { return found[i].prio > found[j].prio })
	out := make([]string, 0, len(found))
	seen := map[string]bool{}
	for _, f := range found {
		if !seen[f.u] {
			seen[f.u] = true
			out = append(out, f.u)
		}
	}
	return inlineDataURIs, out
}

func looksLikeHTML(buf []byte, contentType string) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml") {
		return true
	}
	head := bytes.TrimSpace(buf)
	if len(head) > 256 {
		head = head[:256]
	}
	lowerHead := bytes.ToLower(head)
	return bytes.HasPrefix(lowerHead, []byte("<!doctype html")) || bytes.HasPrefix(lowerHead, []byte("<html"))
}

func sniffIconMagicExt(buf []byte) string {
	if len(buf) >= 8 && bytes.Equal(buf[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "png"
	}
	if len(buf) >= 3 && buf[0] == 0xFF && buf[1] == 0xD8 && buf[2] == 0xFF {
		return "jpg"
	}
	if len(buf) >= 12 && bytes.Equal(buf[:4], []byte("RIFF")) && bytes.Equal(buf[8:12], []byte("WEBP")) {
		return "webp"
	}
	if len(buf) >= 6 && (bytes.Equal(buf[:6], []byte("GIF87a")) || bytes.Equal(buf[:6], []byte("GIF89a"))) {
		return "gif"
	}
	if len(buf) >= 4 && ((buf[0] == 0x00 && buf[1] == 0x00 && buf[2] == 0x01 && buf[3] == 0x00) || (buf[0] == 0x00 && buf[1] == 0x00 && buf[2] == 0x02 && buf[3] == 0x00)) {
		return "ico"
	}
	head := buf
	if len(head) > 2048 {
		head = head[:2048]
	}
	lowerHead := bytes.ToLower(bytes.TrimSpace(head))
	if !bytes.HasPrefix(lowerHead, []byte("<!doctype html")) && !bytes.HasPrefix(lowerHead, []byte("<html")) && bytes.Contains(lowerHead, []byte("<svg")) {
		return "svg"
	}
	return ""
}

func validateAndNormalizeIconBytes(buf []byte, contentType, fallbackURL string) ([]byte, string, error) {
	if len(buf) < 16 {
		return nil, "", ledger.NewError(http.StatusBadRequest, "INVALID_ICON_DATA", "图标文件过小或已损坏")
	}
	ext := sniffIconMagicExt(buf)
	if ext == "" {
		detected := detectIconExt(contentType, fallbackURL)
		if detected == "svg" && bytes.Contains(bytes.ToLower(buf), []byte("<svg")) {
			ext = "svg"
		}
	}
	if ext == "" {
		return nil, "", ledger.NewError(http.StatusBadRequest, "UNSUPPORTED_ICON_TYPE", "仅支持 SVG、PNG、WebP、ICO、JPG 或 GIF 图标格式")
	}
	if ext == "svg" {
		clean, sErr := SanitizeSVG(string(buf))
		if sErr != nil {
			return nil, "", sErr
		}
		return []byte(clean), "svg", nil
	}
	return buf, ext, nil
}

func detectIconExt(contentType, fallbackURL string) string {
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch ct {
	case "image/svg+xml":
		return "svg"
	case "image/png":
		return "png"
	case "image/jpeg", "image/jpg":
		return "jpg"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	case "image/x-icon", "image/vnd.microsoft.icon":
		return "ico"
	}
	p := strings.ToLower(strings.Split(fallbackURL, "?")[0])
	for _, ext := range []string{"svg", "png", "webp", "jpg", "jpeg", "ico", "gif"} {
		if strings.HasSuffix(p, "."+ext) {
			if ext == "jpeg" {
				return "jpg"
			}
			return ext
		}
	}
	return ""
}

func extToMime(ext string) string {
	switch ext {
	case "svg":
		return "image/svg+xml; charset=utf-8"
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "webp":
		return "image/webp"
	case "gif":
		return "image/gif"
	case "ico":
		return "image/x-icon"
	default:
		return "application/octet-stream"
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
